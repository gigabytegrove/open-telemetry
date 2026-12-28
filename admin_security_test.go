package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGitHubAPIDestination(t *testing.T) {
	tests := []struct {
		raw   string
		valid bool
	}{
		{
			"https://api.github.com/orgs/gigabytegrove/repos?page=1",
			true,
		},
		{
			"http://api.github.com/orgs/gigabytegrove/repos",
			false,
		},
		{
			"https://api.github.com.example.org/orgs/gigabytegrove/repos",
			false,
		},
		{
			"https://api.github.com@127.0.0.1/orgs/gigabytegrove/repos",
			false,
		},
		{
			"https://api.github.com:443/orgs/gigabytegrove/repos",
			false,
		},
		{
			"https://api.github.com/orgs/another-owner/repos",
			false,
		},
		{
			"https://api.github.com/orgs/gigabytegrove/repos#fragment",
			false,
		},
		{
			"https://127.0.0.1/orgs/gigabytegrove/repos",
			false,
		},
	}

	for _, tt := range tests {
		u, err := url.Parse(tt.raw)
		if err != nil {
			t.Fatal(err)
		}

		if validGitHubAPIDestination(u) != tt.valid {
			t.Fatalf("unexpected destination decision: %s", tt.raw)
		}
	}

	if validGitHubAPIDestination(nil) {
		t.Fatal("nil destination accepted")
	}
}

func TestRepositorySnapshotSessionBinding(t *testing.T) {
	first := httptest.NewRequest("POST", "/admin/repositories/import", nil)
	second := httptest.NewRequest("POST", "/admin/repositories/import", nil)

	first.AddCookie(&http.Cookie{
		Name:  adminCookie,
		Value: secret(),
	})

	second.AddCookie(&http.Cookie{
		Name:  adminCookie,
		Value: secret(),
	})

	key, ok := repositorySessionHash(first)
	if !ok {
		t.Fatal("valid session cookie rejected")
	}

	snapshot := importSnapshot{
		ID:          secret(),
		SessionHash: key,
		Expires:     time.Now().Add(time.Minute),
	}

	if !snapshotOwnedBy(snapshot, first) {
		t.Fatal("snapshot owner rejected")
	}

	if snapshotOwnedBy(snapshot, second) {
		t.Fatal("different session accepted")
	}

	missing := httptest.NewRequest(
		"POST",
		"/admin/repositories/import",
		nil,
	)

	if snapshotOwnedBy(snapshot, missing) {
		t.Fatal("missing session accepted")
	}
}

func TestRepositorySnapshotRevocation(t *testing.T) {
	a := challengeTestApp(t)

	a.repoMu.Lock()
	a.repoImport = importSnapshot{
		ID:      secret(),
		Expires: time.Now().Add(time.Minute),
	}
	a.repoMu.Unlock()

	a.revokeSessions()

	a.repoMu.Lock()
	defer a.repoMu.Unlock()

	if a.repoImport.ID != "" {
		t.Fatal("repository snapshot survived session revocation")
	}
}

func TestAdministrativeAuthorizationCoverage(t *testing.T) {
	a := challengeTestApp(t)
	h := a.routes()

	routes := []struct {
		method string
		path   string
		status int
	}{
		{"GET", "/admin", 303},
		{"GET", "/admin/products", 303},
		{"GET", "/admin/products/register", 303},
		{"GET", "/admin/statistics", 303},
		{"GET", "/admin/devices", 303},
		{"GET", "/admin/security", 303},
		{"GET", "/admin/repositories", 303},
		{"GET", "/admin/password", 303},
		{"POST", "/admin/products", 401},
		{"POST", "/admin/security", 401},
		{"POST", "/admin/password", 401},
		{"POST", "/admin/logout", 401},
		{"POST", "/admin/repositories/discover", 401},
		{"POST", "/admin/repositories/import", 401},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			r := httptest.NewRequest(
				route.method,
				route.path,
				strings.NewReader("csrf=forged"),
			)

			r.Header.Set(
				"Content-Type",
				"application/x-www-form-urlencoded",
			)

			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != route.status {
				t.Fatalf(
					"expected %d, got %d",
					route.status,
					w.Code,
				)
			}

			if route.status == 303 &&
				w.Header().Get("Location") != "/admin/login" {
				t.Fatal("unexpected authentication redirect")
			}
		})
	}
}

func TestAdministrativeCSRFProtection(t *testing.T) {
	a := challengeTestApp(t)

	nonce := secret()
	token := secret()

	// Establish a legitimate server-side session without
	// bypassing the CSRF validation exercised below.
	r := httptest.NewRequest("GET", "/admin", nil)
	r.AddCookie(&http.Cookie{
		Name:  adminCookie,
		Value: token,
	})

	key, ok := repositorySessionHash(r)
	if !ok {
		t.Fatal("could not derive session key")
	}

	a.sessionMu.Lock()

	if a.sessions == nil {
		a.sessions = make(map[[32]byte]adminSession)
	}

	a.sessions[key] = adminSession{
		CSRF:    nonce,
		Created: time.Now(),
		Seen:    time.Now(),
	}

	a.sessionMu.Unlock()

	h := a.routes()

	paths := []string{
		"/admin/products",
		"/admin/security",
		"/admin/password",
		"/admin/logout",
		"/admin/repositories/discover",
		"/admin/repositories/import",
	}

	for _, path := range paths {
		for _, csrf := range []string{"", secret()} {
			form := url.Values{"csrf": {csrf}}

			r := httptest.NewRequest(
				"POST",
				path,
				strings.NewReader(form.Encode()),
			)

			r.Header.Set(
				"Content-Type",
				"application/x-www-form-urlencoded",
			)

			r.AddCookie(&http.Cookie{
				Name:  adminCookie,
				Value: token,
			})

			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != 403 {
				t.Fatalf(
					"%s accepted missing or invalid CSRF: %d",
					path,
					w.Code,
				)
			}
		}
	}
}
