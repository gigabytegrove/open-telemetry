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
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))

	var nonce *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "ggot_login" {
			nonce = c
		}
	}
	if nonce == nil {
		t.Fatal("missing login nonce")
	}

	post := func(code string) *httptest.ResponseRecorder {
		form := url.Values{
			"username": {"admin"},
			"password": {password},
			"csrf":     {nonce.Value},
			"code":     {code},
		}
		r := httptest.NewRequest(
			"POST", "/admin/login",
			strings.NewReader(form.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(nonce)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w = post("")
	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie && c.Value != "" {
			t.Fatal("password-only authentication bypassed TOTP")
		}
	}

	w = post(totpCode(secret, time.Now().Unix()/30))
	if w.Code != 303 {
		t.Fatalf("valid two-factor login failed: %d", w.Code)
	}

	found := false
	for _, c := range w.Result().Cookies() {
		if c.Name == adminCookie && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("two-factor login did not issue session")
	}
}
