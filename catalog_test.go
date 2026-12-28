package main

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type githubTransportFunc func(*http.Request) (*http.Response, error)

func (f githubTransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVisibilityMigrationAndPrivateStatistics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec("CREATE TABLE products(slug TEXT PRIMARY KEY,name TEXT NOT NULL,prefix TEXT NOT NULL UNIQUE,ha INTEGER NOT NULL,devices INTEGER NOT NULL,enabled INTEGER NOT NULL DEFAULT 0); INSERT INTO products VALUES('internal-example','Undisclosed Example','INT',0,0,1)")
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO installs VALUES(?,?,?,?,?,?,?)", "INT-550e8400-e29b-41d4-a716-446655440000", "internal-example", []byte{1}, "1.0", "", time.Now().Unix(), "")
	if err != nil {
		t.Fatal(err)
	}
	var enabled, listed bool
	if err = db.QueryRow("SELECT enabled,listed FROM products WHERE slug='internal-example'").Scan(&enabled, &listed); err != nil || !enabled || listed {
		t.Fatalf("migration changed private reporting: %v %v %v", enabled, listed, err)
	}
	a, err := newApp(db, "test-bootstrap-password-123456789", 365, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/", "/products", "/statistics"} {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", route, nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), "Undisclosed Example") || strings.Contains(w.Body.String(), "internal-example") {
			t.Fatalf("public leak on %s", route)
		}
	}
	var public, admin page
	if a.statistics(&public, true) != nil || a.statistics(&admin, false) != nil || public.Total != 0 || admin.Total != 1 {
		t.Fatalf("incorrect private counts: public %d, admin %d", public.Total, admin.Total)
	}
	_, err = db.Exec("UPDATE products SET listed=0 WHERE slug='monita'")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.QueryRow("SELECT listed FROM products WHERE slug='monita'").Scan(&listed); err != nil || listed {
		t.Fatal("restart changed explicit visibility")
	}
}
func TestGitHubDiscoveryAndSelection(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, err := newApp(db, "test-bootstrap-password-123456789", 365, true)
	if err != nil {
		t.Fatal(err)
	}
	pat := "github_pat_test_not_real_secret"
	calls := 0
	a.githubClient = &http.Client{Transport: githubTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.github.com" || r.URL.Path != "/orgs/gigabytegrove/repos" || r.Header.Get("Authorization") != "Bearer "+pat {
			t.Fatal("bad GitHub request")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`[{"name":"internal-example","full_name":"gigabytegrove/internal-example","private":true,"visibility":"private"},{"name":"not-chosen","full_name":"gigabytegrove/not-chosen","private":false,"visibility":"public"},{"name":"monita","full_name":"gigabytegrove/monita","private":false}]`))}, nil
	})}
	h := a.routes()

	// Repository discovery and import belong to the same
	// authenticated browser session.
	var sessionCookie *http.Cookie

	post := func(path string, values url.Values, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if auth {
			if sessionCookie == nil {
				attachTestSession(
					t, a, r,
					"test-bootstrap-password-123456789",
				)

				cookie, err := r.Cookie(adminCookie)
				if err != nil {
					t.Fatalf("missing authenticated session: %v", err)
				}

				sessionCookie = cookie
			} else {
				r.AddCookie(sessionCookie)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	form := url.Values{"csrf": {a.csrf}, "pat": {pat}}
	if w := post("/admin/repositories/discover", form, false); w.Code != 401 {
		t.Fatal("unauthenticated discovery")
	}
	w := post("/admin/repositories/discover", form, true)
	if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), "gigabytegrove/internal-example") || strings.Contains(w.Body.String(), pat) {
		t.Fatalf("discovery failed: %d", w.Code)
	}
	id := a.repoImport.ID
	full := "gigabytegrove/internal-example"
	data := url.Values{"csrf": {a.csrf}, "import_id": {id}, "selected": {full}, "slug." + full: {"internal-example"}, "prefix." + full: {"INT"}, "name." + full: {"Undisclosed Example"}}
	// A second valid administrator session must not be able
	// to consume the original session's repository snapshot.
	originalSession := sessionCookie
	sessionCookie = nil

	if w = post("/admin/repositories/import", data, true); w.Code != 409 {
		t.Fatalf(
			"cross-session import was not rejected: %d: %s",
			w.Code, w.Body.String(),
		)
	}

	if sessionCookie == nil ||
		sessionCookie.Value == originalSession.Value {
		t.Fatal("test did not establish an independent session")
	}

	// Rejecting the second session must not invalidate the
	// legitimate owner's pending repository import.
	sessionCookie = originalSession

	if w = post("/admin/repositories/import", data, true); w.Code != 303 {
		t.Fatalf("owner import failed %d: %s", w.Code, w.Body.String())
	}
	var repo string
	var enabled, listed bool
	if err = db.QueryRow("SELECT repository,enabled,listed FROM products WHERE slug='internal-example'").Scan(&repo, &enabled, &listed); err != nil || repo != full || enabled || listed {
		t.Fatalf("bad private registration: %v %v %v %v", repo, enabled, listed, err)
	}
	var count int
	db.QueryRow("SELECT count(*) FROM products WHERE slug='not-chosen'").Scan(&count)
	if count != 0 {
		t.Fatal("unselected repository imported")
	}
	if w = post("/admin/repositories/import", data, true); w.Code != 409 {
		t.Fatal("import replay accepted")
	}
	for _, action := range []string{"enable", "show", "hide"} {
		w = post("/admin/products", url.Values{"csrf": {a.csrf}, "slug": {"internal-example"}, "action": {action}}, true)
		if w.Code != 303 {
			t.Fatalf("action %s: %d", action, w.Code)
		}
	}
	if err = db.QueryRow("SELECT enabled,listed FROM products WHERE slug='internal-example'").Scan(&enabled, &listed); err != nil || !enabled || listed {
		t.Fatal("visibility coupled to acceptance")
	}
	for _, path := range []string{"/", "/products", "/statistics"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), "internal-example") || strings.Contains(w.Body.String(), "Undisclosed Example") {
			t.Fatal(fmt.Sprintf("private data leaked on %s", path))
		}
	}
}
