package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPasswordChangeAndPersistence(t *testing.T) {
	dir := t.TempDir()
	db, e := openDB(filepath.Join(dir, "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	old := "test-bootstrap-password-12345678"
	next := "new unique admin passphrase 123"
	path := filepath.Join(dir, "admin-password")
	if e = os.WriteFile(path, []byte(old+"\n"), 0400); e != nil {
		t.Fatal(e)
	}
	a, e := newApp(db, old, 365, false)
	if e != nil {
		t.Fatal(e)
	}
	a.passwordFile = path
	req := func(h http.Handler, method, path, password string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.SetBasicAuth("admin", password)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	h := a.routes()
	base := url.Values{"csrf": {a.csrf}, "current_password": {old}, "new_password": {next}, "confirm_password": {next}}
	if w := req(h, "GET", "/admin/password", old, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Current password") {
		t.Fatal("password form unavailable")
	}
	wrong := url.Values{"csrf": {"wrong"}, "current_password": {old}, "new_password": {next}, "confirm_password": {next}}
	if w := req(h, "POST", "/admin/password", old, wrong); w.Code != 403 {
		t.Fatal("CSRF validation failed")
	}
	base.Set("confirm_password", "different")
	if w := req(h, "POST", "/admin/password", old, base); w.Code != 200 || !strings.Contains(w.Body.String(), "do not match") {
		t.Fatal("mismatch not rejected")
	}
	base.Set("confirm_password", next)
	base.Set("current_password", "incorrect")
	if w := req(h, "POST", "/admin/password", old, base); !strings.Contains(w.Body.String(), "incorrect") {
		t.Fatal("current password not checked")
	}
	base.Set("current_password", old)
	if w := req(h, "POST", "/admin/password", old, base); w.Code != 200 || !strings.Contains(w.Body.String(), "password has been changed") {
		t.Fatalf("change failed: %d", w.Code)
	}
	if w := req(h, "GET", "/admin", old, nil); w.Code != 401 {
		t.Fatal("old credential still works")
	}
	if w := req(h, "GET", "/admin", next, nil); w.Code != 200 {
		t.Fatal("new credential rejected")
	}
	raw, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(raw), next) || !strings.HasPrefix(string(raw), passwordPrefix) {
		t.Fatal("password was not securely persisted")
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0400 {
		t.Fatal("incorrect password file permission")
	}
	restored, e := newApp(db, strings.TrimSpace(string(raw)), 365, false)
	if e != nil {
		t.Fatal(e)
	}
	if w := req(restored.routes(), "GET", "/admin", next, nil); w.Code != 200 {
		t.Fatal("new credential did not survive restart")
	}
	if w := req(restored.routes(), "GET", "/admin", old, nil); w.Code != 401 {
		t.Fatal("old credential accepted after restart")
	}
}
func TestPasswordRateLimit(t *testing.T) {
	db, e := openDB(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a, e := newApp(db, "test-bootstrap-password-12345678", 365, false)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 12; i++ {
		ok, limited := a.authenticate("admin", "wrong", true)
		if ok || limited {
			t.Fatal("unexpected rate limit")
		}
	}
	if ok, limited := a.authenticate("admin", "wrong", true); ok || !limited {
		t.Fatal("missing auth limit")
	}
}

func TestPublicDocumentation(t *testing.T) {
	db, e := openDB(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a, e := newApp(db, "test-bootstrap-password-12345678", 90, false)
	if e != nil {
		t.Fatal(e)
	}
	for path, phrase := range map[string]string{"/": "The data contract", "/privacy": "90-day retention window", "/transparency": "The lifecycle of a report", "/faq": "Why not just count downloads", "/protocol": "Submit a report", "/products": "Server acceptance is not the same", "/statistics": "Public figures are not currently available"} {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), phrase) || w.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("public page %s failed: %d", path, w.Code)
		}
	}
	// The public overview must name the whole registered portfolio, not just one integration.
	for _, path := range []string{"/", "/products", "/faq"} {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		for _, productName := range []string{"Monita", "Calden", "RecipeCove", "YayMo", "Zero1NAS", "Zero1Connect", "SimpleSCP", "NPM Improved", "OS Central", "Tapo Local", "Monita for Home Assistant", "Ho-Smart-HA", "HA Probulator", "HASDR"} {
			if !strings.Contains(w.Body.String(), productName) {
				t.Errorf("%s does not mention %s", path, productName)
			}
		}
	}
	wider := httptest.NewRecorder()
	a.routes().ServeHTTP(wider, httptest.NewRequest("GET", "/products", nil))
	for _, phrase := range []string{"ADSB1090", "Zero1Local", "Syncria", "Beacon", "SpamGate", "not separately registered"} {
		if !strings.Contains(wider.Body.String(), phrase) {
			t.Errorf("Software directory missing %s", phrase)
		}
	}
	protocol := httptest.NewRecorder()
	a.routes().ServeHTTP(protocol, httptest.NewRequest("GET", "/protocol", nil))
	if !strings.Contains(protocol.Body.String(), "MON-550e8400") || !strings.Contains(protocol.Body.String(), "HAP-550e8400") {
		t.Fatal("protocol missing both standard and HA examples")
	}
	var registered, enabled int
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(SUM(enabled),0) FROM products").Scan(&registered, &enabled); err != nil || registered != 14 || enabled != 0 {
		t.Fatalf("unexpected registration changes: %d registered, %d enabled, %v", registered, enabled, err)
	}
	r := httptest.NewRequest("POST", "/lookup", strings.NewReader("installation_id=invalid"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Header().Get("X-Robots-Tag") != "noindex, nofollow" || !strings.Contains(w.Body.String(), "No retained records") {
		t.Fatal("lookup privacy or empty state failed")
	}
}
