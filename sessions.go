package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"net/http"
	"os"
	"strings"
	"time"
)

const adminCookie = "ggot_session"
const challengeCookie = "ggot_challenge"
const challengeLifetime = 5 * time.Minute

// A process-local key invalidates unfinished challenges on restart.
var challengeKey = func() [32]byte {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		panic(err)
	}
	return key
}()

func (a *app) challengeMAC(payload []byte, nonce string) []byte {
	mac := hmac.New(sha256.New, challengeKey[:])
	mac.Write(payload)
	mac.Write([]byte(nonce))
	mac.Write(a.password.hash[:])
	mac.Write(a.password.salt)
	return mac.Sum(nil)
}

func (a *app) issueChallenge(w http.ResponseWriter, r *http.Request, nonce string) {
	payload := make([]byte, 40)
	binary.BigEndian.PutUint64(payload[:8], uint64(time.Now().Add(challengeLifetime).Unix()))
	if _, err := rand.Read(payload[8:]); err != nil {
		panic(err)
	}
	token := append(payload, a.challengeMAC(payload, nonce)...)
	http.SetCookie(w, &http.Cookie{
		Name:     challengeCookie,
		Value:    base64.RawURLEncoding.EncodeToString(token),
		Path:     "/admin/login",
		HttpOnly: true,
		Secure:   secureAdminCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(challengeLifetime.Seconds()),
	})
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

func (a *app) validChallenge(r *http.Request, nonce string) bool {
	cookie, err := r.Cookie(challengeCookie)
	if err != nil || len(cookie.Value) != 96 {
		return false
	}
	token, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || len(token) != 72 {
		return false
	}
	expiry := binary.BigEndian.Uint64(token[:8])
	if expiry <= uint64(time.Now().Unix()) {
		return false
	}
	return hmac.Equal(token[40:], a.challengeMAC(token[:40], nonce))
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
	defer a.sessionMu.Unlock()
	clear(a.sessions)
}

func (a *app) loginPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.session(r); ok {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}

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

	var enabled int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM admin_totp").Scan(&enabled); err != nil {
		http.Error(w, "Authentication unavailable.", 503)
		return
	}

	if secondStage {
		if enabled == 0 || !a.validChallenge(r, nonce.Value) {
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
			p.TOTPEnabled = true
			p.Error = "Incorrect authenticator or recovery code."
			a.render(w, "login", p)
			return
		}
		clearChallenge(w, r)
	} else {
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

		if enabled != 0 {
			a.issueChallenge(w, r, nonce.Value)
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

	setAdminCookie(w, r, "", -1)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}
