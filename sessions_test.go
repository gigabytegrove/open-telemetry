package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise real session validation in existing product tests.
// A fixed test CSRF value preserves their existing form assertions.
func attachTestSession(t *testing.T, a *app, r *http.Request, password string) {
	t.Helper()

	if !a.password.verify(password) {
		return
	}

	value := secret()
	now := time.Now()

	a.sessionMu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[[32]byte]adminSession)
	}
	a.sessions[sha256.Sum256([]byte(value))] = adminSession{
		CSRF:    a.csrf,
		Created: now,
		Seen:    now,
	}
	a.sessionMu.Unlock()

	r.AddCookie(&http.Cookie{
		Name:  adminCookie,
		Value: value,
	})
}

func TestNativeAdminSession(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	password := "test-bootstrap-password-123456789"
	a, err := newApp(db, password, 365, false)
	if err != nil {
		t.Fatal(err)
	}

	h := a.routes()

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin", nil))

	if w.Code != 303 ||
		w.Header().Get("Location") != "/admin/login" ||
		w.Header().Get("WWW-Authenticate") != "" {
		t.Fatal("Native login redirect failed")
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))

	if w.Code != 200 {
		t.Fatal("Login page unavailable")
	}

	var nonce *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "ggot_login" {
			nonce = c
		}
	}
	if nonce == nil {
		t.Fatal("Missing login CSRF cookie")
	}

	form := url.Values{
		"username": {"admin"},
		"password": {password},
		"csrf":     {nonce.Value},
	}

	r := httptest.NewRequest(
		"POST",
		"/admin/login",
		strings.NewReader(form.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(nonce)

	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 303 {
		t.Fatalf("Login failed: %d", w.Code)
	}

	var sessionCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie {
			sessionCookie = c
		}
	}

	if sessionCookie == nil ||
		!sessionCookie.HttpOnly ||
		!sessionCookie.Secure ||
		sessionCookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("Insecure or missing session cookie")
	}

	r = httptest.NewRequest("GET", "/admin", nil)
	r.AddCookie(sessionCookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 200 {
		t.Fatal("Authenticated administration unavailable")
	}

	session, ok := a.session(r)
	if !ok || session.CSRF == "" {
		t.Fatal("Missing authenticated CSRF token")
	}

	logout := url.Values{"csrf": {session.CSRF}}
	r = httptest.NewRequest(
		"POST",
		"/admin/logout",
		strings.NewReader(logout.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(sessionCookie)

	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 303 {
		t.Fatal("Logout failed")
	}

	r = httptest.NewRequest("GET", "/admin", nil)
	r.AddCookie(sessionCookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 303 {
		t.Fatal("Revoked session remained authenticated")
	}
}
