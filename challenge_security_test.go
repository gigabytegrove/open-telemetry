package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func challengeTestApp(t *testing.T) *app {
	t.Helper()

	db, err := openDB(filepath.Join(t.TempDir(), "security.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	a, err := newApp(
		db,
		"security-test-password-123456789",
		365,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	return a
}

func issueTestChallenge(
	t *testing.T,
	a *app,
	nonce string,
) *http.Request {
	t.Helper()

	r := httptest.NewRequest("POST", "/admin/login", nil)
	w := httptest.NewRecorder()

	if !a.issueChallenge(w, r, nonce) {
		t.Fatal("challenge issuance failed")
	}

	for _, c := range w.Result().Cookies() {
		if c.Name != challengeCookie {
			continue
		}

		if !c.HttpOnly ||
			!c.Secure ||
			c.SameSite != http.SameSiteStrictMode ||
			c.Path != "/admin/login" ||
			c.MaxAge != int(challengeLifetime.Seconds()) {
			t.Fatal("challenge cookie security requirements failed")
		}

		r.AddCookie(c)
		return r
	}

	t.Fatal("missing challenge cookie")
	return nil
}

func TestChallengeSingleUse(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()
	r := issueTestChallenge(t, a, nonce)

	if !a.validChallenge(r, nonce) {
		t.Fatal("valid challenge rejected")
	}

	if !a.consumeChallenge(r, nonce) {
		t.Fatal("challenge consumption failed")
	}

	if a.validChallenge(r, nonce) ||
		a.consumeChallenge(r, nonce) {
		t.Fatal("consumed challenge accepted")
	}
}

func TestChallengeNonceBinding(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()
	r := issueTestChallenge(t, a, nonce)

	if a.validChallenge(r, secret()) ||
		a.consumeChallenge(r, secret()) {
		t.Fatal("challenge accepted with incorrect nonce")
	}

	if !a.validChallenge(r, nonce) {
		t.Fatal("correct nonce rejected")
	}
}

func TestChallengeExpiration(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()
	r := issueTestChallenge(t, a, nonce)

	c, err := r.Cookie(challengeCookie)
	if err != nil {
		t.Fatal(err)
	}

	key := sha256.Sum256([]byte(c.Value))

	a.sessionMu.Lock()
	challenge := a.loginChallenges[key]
	challenge.Expires = time.Now().Add(-time.Second)
	a.loginChallenges[key] = challenge
	a.sessionMu.Unlock()

	if a.validChallenge(r, nonce) ||
		a.consumeChallenge(r, nonce) {
		t.Fatal("expired challenge accepted")
	}
}

func TestChallengeRevocation(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()
	r := issueTestChallenge(t, a, nonce)

	a.revokeSessions()

	if a.validChallenge(r, nonce) {
		t.Fatal("challenge survived session revocation")
	}

	r = issueTestChallenge(t, a, nonce)
	a.revokeChallenge(r)

	if a.validChallenge(r, nonce) {
		t.Fatal("individually revoked challenge accepted")
	}
}

func TestChallengeFailureLimit(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()
	r := issueTestChallenge(t, a, nonce)

	for i := 1; i < maximumChallengeFailures; i++ {
		if !a.failChallenge(r) {
			t.Fatalf("challenge revoked prematurely at failure %d", i)
		}
	}

	if a.failChallenge(r) {
		t.Fatal("challenge exceeded failure limit")
	}

	if a.validChallenge(r, nonce) {
		t.Fatal("exhausted challenge accepted")
	}
}

func TestChallengeReplacement(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()

	first := issueTestChallenge(t, a, nonce)
	second := issueTestChallenge(t, a, nonce)

	if a.validChallenge(first, nonce) {
		t.Fatal("superseded challenge accepted")
	}

	if !a.validChallenge(second, nonce) {
		t.Fatal("replacement challenge rejected")
	}
}

func TestChallengeCapacity(t *testing.T) {
	a := challengeTestApp(t)

	for i := 0; i < maximumChallenges; i++ {
		issueTestChallenge(t, a, secret())
	}

	r := httptest.NewRequest("POST", "/admin/login", nil)
	w := httptest.NewRecorder()

	if a.issueChallenge(w, r, secret()) {
		t.Fatal("challenge capacity exceeded")
	}

	a.sessionMu.Lock()
	count := len(a.loginChallenges)
	a.sessionMu.Unlock()

	if count != maximumChallenges {
		t.Fatalf("unexpected challenge count: %d", count)
	}
}

func TestChallengeUnknownToken(t *testing.T) {
	a := challengeTestApp(t)
	nonce := secret()

	r := httptest.NewRequest("POST", "/admin/login", nil)

	r.AddCookie(&http.Cookie{
		Name:  challengeCookie,
		Value: secret(),
	})

	if a.validChallenge(r, nonce) ||
		a.consumeChallenge(r, nonce) {
		t.Fatal("unknown challenge accepted")
	}
}
