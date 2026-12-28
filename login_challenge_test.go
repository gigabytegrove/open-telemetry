package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestConditionalLoginChallenge(t *testing.T) {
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

	getLogin := func() *http.Cookie {
		t.Helper()

		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))

		if w.Code != 200 {
			t.Fatalf("Login page returned %d", w.Code)
		}

		if strings.Contains(w.Body.String(), `name="code"`) {
			t.Fatal("Initial login exposed authenticator field")
		}

		for _, c := range w.Result().Cookies() {
			if c.Name == "ggot_login" {
				return c
			}
		}

		t.Fatal("Missing login nonce")
		return nil
	}

	post := func(form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			"POST",
			"/admin/login",
			strings.NewReader(form.Encode()),
		)

		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		for _, c := range cookies {
			r.AddCookie(c)
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	nonce := getLogin()

	w := post(url.Values{
		"username": {"admin"},
		"password": {password},
		"csrf":     {nonce.Value},
	}, nonce)

	if w.Code != 303 {
		t.Fatalf("Non-TOTP login returned %d", w.Code)
	}

	_, err = db.Exec(
		"INSERT INTO admin_totp(id,secret,last_step) VALUES(1,?,0)",
		"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
	)
	if err != nil {
		t.Fatal(err)
	}

	nonce = getLogin()

	w = post(url.Values{
		"username": {"admin"},
		"password": {"incorrect"},
		"csrf":     {nonce.Value},
	}, nonce)

	if strings.Contains(w.Body.String(), `name="code"`) {
		t.Fatal("Invalid password exposed authenticator challenge")
	}

	w = post(url.Values{
		"username": {"admin"},
		"password": {password},
		"csrf":     {nonce.Value},
	}, nonce)

	if w.Code != 200 ||
		!strings.Contains(w.Body.String(), `name="code"`) ||
		strings.Contains(w.Body.String(), `name="password"`) {
		t.Fatal("Expected separate authenticator challenge")
	}

	var challenge *http.Cookie

	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie && c.MaxAge >= 0 {
			t.Fatal("Session issued before second factor")
		}

		if c.Name == challengeCookie && c.MaxAge > 0 {
			challenge = c
		}
	}

	if challenge == nil || !challenge.HttpOnly || !challenge.Secure {
		t.Fatal("Missing secure challenge cookie")
	}

	w = post(url.Values{
		"stage": {"challenge"},
		"csrf":  {nonce.Value},
		"code":  {"invalid-code"},
	}, nonce, challenge)

	if w.Code != 200 ||
		!strings.Contains(w.Body.String(), `name="code"`) {
		t.Fatal("Invalid code did not preserve challenge")
	}

	w = post(url.Values{
		"stage": {"challenge"},
		"csrf":  {nonce.Value},
		"code":  {"123456"},
	}, nonce)

	if w.Code == 303 {
		t.Fatal("Second-factor stage bypassed challenge verification")
	}

	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie && c.MaxAge >= 0 {
			t.Fatal("Unauthorized session issued")
		}
	}
}
