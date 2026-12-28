package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTOTPKnownVector(t *testing.T) {
	secret := totpEncoding.EncodeToString(
		[]byte("12345678901234567890"),
	)
	if got := totpCode(secret, 1); got != "287082" {
		t.Fatalf("unexpected RFC test vector: %s", got)
	}
}

func TestTOTPReplayAndRecovery(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	a, err := newApp(db, "test-bootstrap-password-123456789", 365, false)
	if err != nil {
		t.Fatal(err)
	}

	if valid, err := a.verifySecondFactor(""); err != nil || !valid {
		t.Fatal("disabled TOTP rejected login")
	}

	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = db.Exec(
		"INSERT INTO admin_totp(id,secret,last_step) VALUES(1,?,-1)",
		secret,
	); err != nil {
		t.Fatal(err)
	}

	code := totpCode(secret, time.Now().Unix()/30)

	if valid, err := a.verifySecondFactor(code); err != nil || !valid {
		t.Fatal("valid TOTP rejected")
	}

	if valid, err := a.verifySecondFactor(code); err != nil || valid {
		t.Fatal("TOTP replay accepted")
	}

	codes, err := newRecoveryCodes()
	if err != nil || len(codes) != 10 {
		t.Fatal("recovery generation failed")
	}

	if _, err = db.Exec(
		"INSERT INTO admin_recovery(hash) VALUES(?)",
		recoveryHash(codes[0]),
	); err != nil {
		t.Fatal(err)
	}

	if valid, err := a.verifySecondFactor(codes[0]); err != nil || !valid {
		t.Fatal("valid recovery code rejected")
	}

	if valid, err := a.verifySecondFactor(codes[0]); err != nil || valid {
		t.Fatal("recovery code replay accepted")
	}

	if err = resetTOTP(db); err != nil {
		t.Fatal(err)
	}

	if enabled, err := a.totpEnabled(); err != nil || enabled {
		t.Fatal("TOTP reset failed")
	}
}

func TestTOTPGatesNativeLogin(t *testing.T) {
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

	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = db.Exec(
		"INSERT INTO admin_totp(id,secret,last_step) VALUES(1,?,-1)",
		secret,
	); err != nil {
		t.Fatal(err)
	}

	h := a.routes()

	getNonce := func() *http.Cookie {
		t.Helper()

		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))

		if w.Code != 200 {
			t.Fatalf("login page returned %d", w.Code)
		}

		if strings.Contains(w.Body.String(), `name="code"`) {
			t.Fatal("initial login exposed authenticator field")
		}

		for _, c := range w.Result().Cookies() {
			if c.Name == "ggot_login" && c.Value != "" {
				return c
			}
		}

		t.Fatal("missing login nonce")
		return nil
	}

	post := func(
		form url.Values,
		cookies ...*http.Cookie,
	) *httptest.ResponseRecorder {
		t.Helper()

		r := httptest.NewRequest(
			"POST",
			"/admin/login",
			strings.NewReader(form.Encode()),
		)

		r.Header.Set(
			"Content-Type",
			"application/x-www-form-urlencoded",
		)

		for _, c := range cookies {
			r.AddCookie(c)
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	assertNoSession := func(w *httptest.ResponseRecorder) {
		t.Helper()

		for _, c := range w.Result().Cookies() {
			if c.Name == adminCookie && c.Value != "" {
				t.Fatal("unauthorized session issued")
			}
		}
	}

	begin := func(nonce *http.Cookie) *http.Cookie {
		t.Helper()

		w := post(url.Values{
			"username": {"admin"},
			"password": {password},
			"csrf":     {nonce.Value},
		}, nonce)

		assertNoSession(w)

		if w.Code != 200 ||
			!strings.Contains(w.Body.String(), `name="code"`) ||
			strings.Contains(w.Body.String(), `name="password"`) {
			t.Fatalf("expected separate authenticator challenge: %d", w.Code)
		}

		for _, c := range w.Result().Cookies() {
			if c.Name == challengeCookie &&
				c.Value != "" &&
				c.MaxAge > 0 {

				if !c.HttpOnly ||
					!c.Secure ||
					c.SameSite != http.SameSiteStrictMode {
					t.Fatal("insecure challenge cookie")
				}

				return c
			}
		}

		t.Fatal("missing authenticator challenge cookie")
		return nil
	}

	nonce := getNonce()
	challenge := begin(nonce)

	code := totpCode(secret, time.Now().Unix()/30)

	form := url.Values{
		"stage": {"challenge"},
		"csrf":  {nonce.Value},
		"code":  {code},
	}

	// A valid code without the password-stage challenge must fail.
	w := post(form, nonce)

	assertNoSession(w)

	if w.Code == 303 {
		t.Fatal("challenge bypass accepted")
	}

	// Complete the actual two-stage login.
	w = post(form, nonce, challenge)

	if w.Code != 303 {
		t.Fatalf("valid two-factor login failed: %d", w.Code)
	}

	var sessionCookie *http.Cookie

	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie && c.Value != "" {
			sessionCookie = c
		}
	}

	if sessionCookie == nil {
		t.Fatal("two-factor login did not issue session")
	}

	// Verify the resulting session can access administration.
	r := httptest.NewRequest("GET", "/admin", nil)
	r.AddCookie(sessionCookie)

	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 200 {
		t.Fatalf("authenticated administration returned %d", w.Code)
	}

	// A fresh password-stage challenge must not permit TOTP replay.
	nonce = getNonce()
	challenge = begin(nonce)

	w = post(url.Values{
		"stage": {"challenge"},
		"csrf":  {nonce.Value},
		"code":  {code},
	}, nonce, challenge)

	assertNoSession(w)

	if w.Code == 303 {
		t.Fatal("reused authenticator code accepted")
	}
}
