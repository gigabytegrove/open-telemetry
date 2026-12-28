package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
	"time"
)

const adminCookie = "ggot_session"
const challengeCookie = "ggot_challenge"
const challengeLifetime = 5 * time.Minute
const maximumChallenges = 64
const maximumChallengeFailures = 5

type loginChallenge struct {
	NonceHash [32]byte
	Expires   time.Time
	Failures  int
}

// All challenge state is protected by sessionMu.
// Raw challenge tokens are never retained by the server.
func (a *app) issueChallenge(
	w http.ResponseWriter,
	r *http.Request,
	nonce string,
) bool {
	token := secret()
	key := sha256.Sum256([]byte(token))
	nonceHash := sha256.Sum256([]byte(nonce))
	now := time.Now()

	a.sessionMu.Lock()

	if a.loginChallenges == nil {
		a.loginChallenges = make(map[[32]byte]loginChallenge)
	}

	for k, challenge := range a.loginChallenges {
		if !now.Before(challenge.Expires) ||
			challenge.NonceHash == nonceHash {
			delete(a.loginChallenges, k)
		}
	}

	if len(a.loginChallenges) >= maximumChallenges {
		a.sessionMu.Unlock()
		return false
	}

	a.loginChallenges[key] = loginChallenge{
		NonceHash: nonceHash,
		Expires:   now.Add(challengeLifetime),
	}

	a.sessionMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     challengeCookie,
		Value:    token,
		Path:     "/admin/login",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(challengeLifetime.Seconds()),
	})

	return true
}

func clearChallenge(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     challengeCookie,
		Path:     "/admin/login",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func challengeDigest(r *http.Request) ([32]byte, bool) {
	cookie, err := r.Cookie(challengeCookie)

	if err != nil || len(cookie.Value) != 43 {
		return [32]byte{}, false
	}

	return sha256.Sum256([]byte(cookie.Value)), true
}

func (a *app) validChallenge(
	r *http.Request,
	nonce string,
) bool {
	key, ok := challengeDigest(r)
	if !ok {
		return false
	}

	nonceHash := sha256.Sum256([]byte(nonce))

	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()

	challenge, ok := a.loginChallenges[key]
	if !ok {
		return false
	}

	if !time.Now().Before(challenge.Expires) ||
		challenge.Failures >= maximumChallengeFailures {
		delete(a.loginChallenges, key)
		return false
	}

	return subtle.ConstantTimeCompare(
		challenge.NonceHash[:],
		nonceHash[:],
	) == 1
}

func (a *app) revokeChallenge(r *http.Request) {
	key, ok := challengeDigest(r)
	if !ok {
		return
	}

	a.sessionMu.Lock()
	delete(a.loginChallenges, key)
	a.sessionMu.Unlock()
}

func (a *app) failChallenge(r *http.Request) bool {
	key, ok := challengeDigest(r)
	if !ok {
		return false
	}

	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()

	challenge, ok := a.loginChallenges[key]
	if !ok {
		return false
	}

	challenge.Failures++

	if challenge.Failures >= maximumChallengeFailures ||
		!time.Now().Before(challenge.Expires) {
		delete(a.loginChallenges, key)
		return false
	}

	a.loginChallenges[key] = challenge
	return true
}

// Atomically consumes a successfully verified challenge.
func (a *app) consumeChallenge(
	r *http.Request,
	nonce string,
) bool {
	key, ok := challengeDigest(r)
	if !ok {
		return false
	}

	nonceHash := sha256.Sum256([]byte(nonce))

	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()

	challenge, ok := a.loginChallenges[key]
	if !ok {
		return false
	}

	if !time.Now().Before(challenge.Expires) ||
		challenge.Failures >= maximumChallengeFailures {
		delete(a.loginChallenges, key)
		return false
	}

	if subtle.ConstantTimeCompare(
		challenge.NonceHash[:],
		nonceHash[:],
	) != 1 {
		return false
	}

	delete(a.loginChallenges, key)
	return true
}

const sessionLifetime = 12 * time.Hour
const sessionIdle = 30 * time.Minute
const maximumSessions = 64

type adminSession struct {
	CSRF    string
	Created time.Time
	Seen    time.Time
}

func (a *app) session(r *http.Request) (adminSession, bool) {
	c, err := r.Cookie(adminCookie)
	if err != nil || len(c.Value) != 43 {
		return adminSession{}, false
	}

	key := sha256.Sum256([]byte(c.Value))
	now := time.Now()

	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()

	s, ok := a.sessions[key]
	if !ok {
		return adminSession{}, false
	}

	if now.Sub(s.Created) >= sessionLifetime ||
		now.Sub(s.Seen) >= sessionIdle {
		delete(a.sessions, key)
		return adminSession{}, false
	}

	s.Seen = now
	a.sessions[key] = s
	return s, true
}

func (a *app) sessionCSRF(r *http.Request) string {
	s, ok := a.session(r)
	if !ok {
		return ""
	}
	return s.CSRF
}

func (a *app) validCSRF(r *http.Request) bool {
	expected := a.sessionCSRF(r)
	return expected != "" &&
		subtle.ConstantTimeCompare(
			[]byte(expected),
			[]byte(r.PostForm.Get("csrf")),
		) == 1
}

func secureAdminCookie(r *http.Request) bool {
	return r.TLS != nil ||
		os.Getenv("TELEMETRY_ADMIN_SECURE_COOKIE") != "false"
}

func setAdminCookie(w http.ResponseWriter, r *http.Request, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    value,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   age,
	})
}

func (a *app) revokeSessions() {
	a.sessionMu.Lock()
	clear(a.sessions)
	clear(a.loginChallenges)
	a.sessionMu.Unlock()

	a.revokeRepositoryImport()
}

func (a *app) loginPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.session(r); ok {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

	a.revokeChallenge(r)
	clearChallenge(w, r)
	nonce := secret()

	http.SetCookie(w, &http.Cookie{
		Name:     "ggot_login",
		Value:    nonce,
		Path:     "/admin/login",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   600,
	})

	a.render(w, "login", page{
		Title:   "Administrator sign in",
		Current: "login",
		CSRF:    nonce,
	})
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	if r.ParseForm() != nil {
		http.Error(w, "Invalid form.", 400)
		return
	}

	nonce, err := r.Cookie("ggot_login")
	if err != nil || len(nonce.Value) != 43 ||
		subtle.ConstantTimeCompare(
			[]byte(nonce.Value),
			[]byte(r.PostForm.Get("csrf")),
		) != 1 {
		http.Error(w, "Sign-in form expired. Reload the sign-in page.", 403)
		return
	}

	p := page{
		Title:   "Administrator sign in",
		Current: "login",
		CSRF:    nonce.Value,
	}

	username := strings.TrimSpace(r.PostForm.Get("username"))
	password := r.PostForm.Get("password")

	a.passwordMu.Lock()
	defer a.passwordMu.Unlock()

	now := time.Now()
	if now.Sub(a.authWindow) >= time.Minute {
		a.authWindow = now
		a.authFailures = 0
	}

	if a.authFailures >= 12 {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Too many sign-in attempts. Retry in one minute.", 429)
		return
	}

	secondStage := r.PostForm.Get("stage") == "challenge"

	enabled, err := a.totpEnabled()
	if err != nil {
		http.Error(w, "Authentication unavailable.", 503)
		return
	}

	if secondStage {
		if !enabled || !a.validChallenge(r, nonce.Value) {
			clearChallenge(w, r)
			p.Error = "Sign-in challenge expired. Enter your password again."
			a.render(w, "login", p)
			return
		}

		valid, err := a.verifySecondFactor(r.PostForm.Get("code"))
		if err != nil {
			http.Error(w, "Authentication unavailable.", 503)
			return
		}
		if !valid {
			a.authFailures++

			if a.failChallenge(r) {
				p.TOTPEnabled = true
				p.Error = "Incorrect authenticator or recovery code."
			} else {
				clearChallenge(w, r)
				p.Error = "Sign-in challenge expired. Enter your password again."
			}

			a.render(w, "login", p)
			return
		}

		if !a.consumeChallenge(r, nonce.Value) {
			clearChallenge(w, r)
			http.Error(w, "Sign-in challenge expired.", 403)
			return
		}

		clearChallenge(w, r)
	} else {
		a.revokeChallenge(r)
		clearChallenge(w, r)

		if username != "admin" || !a.password.verify(password) {
			a.authFailures++
			p.Error = "Incorrect username or password."
			a.render(w, "login", p)
			return
		}

		if a.password.salt == nil && a.passwordFile != "" {
			credential, err := writeAdminCredential(a.passwordFile, password)
			if err != nil {
				http.Error(w, "Unable to migrate administrator credential.", 503)
				return
			}
			a.password = credential
		}

		if enabled {
			if !a.issueChallenge(w, r, nonce.Value) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "Authentication temporarily unavailable.", 503)
				return
			}
			p.TOTPEnabled = true
			a.render(w, "login", p)
			return
		}
	}

	a.authFailures = 0

	value := secret()
	key := sha256.Sum256([]byte(value))

	a.sessionMu.Lock()

	if a.sessions == nil {
		a.sessions = make(map[[32]byte]adminSession)
	}

	for k, s := range a.sessions {
		if now.Sub(s.Created) >= sessionLifetime ||
			now.Sub(s.Seen) >= sessionIdle {
			delete(a.sessions, k)
		}
	}

	if len(a.sessions) >= maximumSessions {
		a.sessionMu.Unlock()
		http.Error(w, "Session capacity reached. Sign out another session.", 503)
		return
	}

	if old, err := r.Cookie(adminCookie); err == nil {
		delete(a.sessions, sha256.Sum256([]byte(old.Value)))
	}

	a.sessions[key] = adminSession{
		CSRF:    secret(),
		Created: now,
		Seen:    now,
	}

	a.sessionMu.Unlock()

	setAdminCookie(w, r, value, int(sessionLifetime.Seconds()))

	http.SetCookie(w, &http.Cookie{
		Name:     "ggot_login",
		Path:     "/admin/login",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})

	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	if r.ParseForm() != nil || !a.validCSRF(r) {
		http.Error(w, "Invalid form.", 403)
		return
	}

	if c, err := r.Cookie(adminCookie); err == nil {
		a.sessionMu.Lock()
		delete(a.sessions, sha256.Sum256([]byte(c.Value)))
		a.sessionMu.Unlock()
	}

	a.repoMu.Lock()
	if snapshotOwnedBy(a.repoImport, r) {
		a.repoImport = importSnapshot{}
	}
	a.repoMu.Unlock()

	setAdminCookie(w, r, "", -1)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}
