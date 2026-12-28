package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReportingLifecycle(t *testing.T) {
	db, e := openDB(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a, e := newApp(db, "test-admin-password-long-enough", 365, true)
	if e != nil {
		t.Fatal(e)
	}
	h := a.routes()
	key := secret()
	id := "TPL-550e8400-e29b-41d4-a716-446655440000"
	payload := map[string]any{"product": "tapo-local", "version": "0.8.5", "installation_id": id, "home_assistant_version": "2026.12.0", "device_statistics": map[string]any{"total_devices": 3, "models": map[string]int{"KS200": 2, "DL100": 1}}}
	req := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("wanted %d got %d: %s", status, w.Code, w.Body.String())
		}
	}
	expect(req("POST", "/api/v1/reports", key, payload), 503)
	if _, e = db.Exec("UPDATE products SET enabled=1 WHERE slug='tapo-local'"); e != nil {
		t.Fatal(e)
	}
	expect(req("POST", "/api/v1/reports", "", payload), 401)
	payload["ip"] = "1.2.3.4"
	expect(req("POST", "/api/v1/reports", key, payload), 400)
	delete(payload, "ip")
	expect(req("POST", "/api/v1/reports", key, payload), 200)
	expect(req("POST", "/api/v1/reports", secret(), payload), 403)
	w := req("POST", "/api/v1/reports", key, payload)
	expect(w, 200)
	if !strings.Contains(w.Body.String(), "deduplicated") {
		t.Fatal("duplicate not detected")
	}
	v, e := a.getView(id)
	if e != nil || len(v.History) != 1 || v.Devices == nil || v.Devices.Total != 3 {
		t.Fatalf("bad view: %+v %v", v, e)
	}
	r := httptest.NewRequest("POST", "/lookup", strings.NewReader("installation_id="+id+"&action=export"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(w, 200)
	if !strings.Contains(w.Body.String(), "KS200") || strings.Contains(w.Body.String(), key) {
		t.Fatal("invalid export")
	}
	if _, e = db.Exec("UPDATE installs SET last_contact=last_contact-3601"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE reports SET contact=contact-3601"); e != nil {
		t.Fatal(e)
	}
	delete(payload, "device_statistics")
	payload["version"] = "0.8.6"
	expect(req("POST", "/api/v1/reports", key, payload), 200)
	v, e = a.getView(id)
	if e != nil || len(v.History) != 2 || v.Devices != nil {
		t.Fatal("withdrawal failed")
	}
	expect(req("DELETE", "/api/v1/installations", secret(), map[string]string{"installation_id": id}), 404)
	expect(req("DELETE", "/api/v1/installations", key, map[string]string{"installation_id": id}), 200)
	var n int
	if e = db.QueryRow("SELECT COUNT(*) FROM reports").Scan(&n); e != nil || n != 0 {
		t.Fatal("cascade failed")
	}
	expect(req("GET", "/admin", "", nil), 303)
	r = httptest.NewRequest("GET", "/admin", nil)
	attachTestSession(t, a, r, "test-admin-password-long-enough")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(w, 200)
	for _, url := range []string{"/", "/privacy", "/protocol", "/products", "/faq", "/transparency", "/statistics", "/site.css", "/logo.svg", "/favicon.png", "/healthz"} {
		expect(req("GET", url, "", nil), 200)
	}
	if _, e = db.Exec("INSERT INTO installs VALUES(?,?,?,?,?,?,?)", id, "tapo-local", []byte{1}, "1.0", "2026.12.0", time.Now().Add(-366*day).Unix(), ""); e != nil {
		t.Fatal(e)
	}
	if e = a.cleanup(); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow("SELECT COUNT(*) FROM installs").Scan(&n); e != nil || n != 0 {
		t.Fatal("retention failed")
	}
}
func TestHTTPHeaders(t *testing.T) {
	db, e := openDB(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a, e := newApp(db, "test-admin-password-long-enough", 365, false)
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("missing security headers")
	}
}
