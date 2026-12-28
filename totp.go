package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func migrateTOTP(db *sql.DB) error {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS admin_totp (
		id INTEGER PRIMARY KEY CHECK(id=1),
		secret TEXT NOT NULL,
		last_step INTEGER NOT NULL DEFAULT -1
	);
	CREATE TABLE IF NOT EXISTS admin_recovery (
		hash TEXT PRIMARY KEY
	);
	CREATE TABLE IF NOT EXISTS admin_totp_pending (
		session_hash TEXT PRIMARY KEY,
		secret TEXT NOT NULL,
		expires INTEGER NOT NULL
	);`)
	return err
}

func newTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(b), nil
}

func totpCode(secret string, step int64) string {
	key, err := totpEncoding.DecodeString(secret)
	if err != nil || step < 0 {
		return ""
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 15)
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

func matchingTOTPStep(secret, code string, now time.Time, last int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, candidate := range []int64{step, step - 1, step + 1} {
		if candidate > last &&
			subtle.ConstantTimeCompare(
				[]byte(totpCode(secret, candidate)),
				[]byte(code),
			) == 1 {
			return candidate, true
		}
	}
	return 0, false
}

func recoveryHash(code string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	hash := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(hash[:])
}

func newRecoveryCodes() ([]string, error) {
	codes := make([]string, 10)
	for i := range codes {
		b := make([]byte, 10)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		raw := totpEncoding.EncodeToString(b)
		codes[i] = raw[:4] + "-" + raw[4:8] + "-" +
			raw[8:12] + "-" + raw[12:]
	}
	return codes, nil
}

func (a *app) verifySecondFactor(code string) (bool, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var secret string
	var last int64

	err = tx.QueryRow(
		"SELECT secret,last_step FROM admin_totp WHERE id=1",
	).Scan(&secret, &last)

	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}

	code = strings.TrimSpace(code)

	if step, ok := matchingTOTPStep(secret, code, time.Now(), last); ok {
		result, err := tx.Exec(
			"UPDATE admin_totp SET last_step=? WHERE id=1 AND last_step<?",
			step, step,
		)
		if err != nil {
			return false, err
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return false, err
		}
		return true, tx.Commit()
	}

	result, err := tx.Exec(
		"DELETE FROM admin_recovery WHERE hash=?",
		recoveryHash(code),
	)
	if err != nil {
		return false, err
	}

	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	return true, tx.Commit()
}

func (a *app) totpEnabled() (bool, error) {
	var n int
	err := a.db.QueryRow(
		"SELECT COUNT(*) FROM admin_totp WHERE id=1",
	).Scan(&n)
	return n == 1, err
}

func sessionFingerprint(r *http.Request) string {
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return ""
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hex.EncodeToString(hash[:])
}

func (a *app) securityPage(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}

	p := page{
		Title:   "Administrator security",
		Current: "admin-security",
		CSRF:    a.sessionCSRF(r),
	}

	var err error
	p.TOTPEnabled, err = a.totpEnabled()
	if err != nil {
		http.Error(w, "Security settings unavailable.", 503)
		return
	}

	if p.TOTPEnabled {
		if err = a.db.QueryRow(
			"SELECT COUNT(*) FROM admin_recovery",
		).Scan(&p.RecoveryRemaining); err != nil {
			http.Error(w, "Security settings unavailable.", 503)
			return
		}
	}

	a.render(w, "security", p)
}

func (a *app) securityAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.auth(w, r) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil || !a.validCSRF(r) {
		http.Error(w, "Invalid form.", 403)
		return
	}

	a.passwordMu.Lock()
	defer a.passwordMu.Unlock()

	now := time.Now()

	if now.Sub(a.authWindow) >= time.Minute {
		a.authWindow = now
		a.authFailures = 0
	}

	if a.authFailures >= 12 {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Too many verification attempts.", 429)
		return
	}

	if !a.password.verify(r.PostForm.Get("password")) {
		a.authFailures++
		http.Error(w, "Current password is incorrect.", 403)
		return
	}

	p := page{
		Title:   "Administrator security",
		Current: "admin-security",
		CSRF:    a.sessionCSRF(r),
	}

	enabled, err := a.totpEnabled()
	if err != nil {
		http.Error(w, "Security settings unavailable.", 503)
		return
	}
	p.TOTPEnabled = enabled

	fingerprint := sessionFingerprint(r)
	action := r.PostForm.Get("action")

	switch action {
	case "begin":
		if enabled {
			http.Error(w, "Two-factor authentication is already enabled.", 409)
			return
		}

		secret, err := newTOTPSecret()
		if err != nil {
			http.Error(w, "Unable to generate setup key.", 503)
			return
		}

		_, err = a.db.Exec(
			"DELETE FROM admin_totp_pending WHERE expires<=?",
			now.Unix(),
		)
		if err != nil {
			http.Error(w, "Unable to initialize setup.", 503)
			return
		}

		_, err = a.db.Exec(`
			INSERT INTO admin_totp_pending(session_hash,secret,expires)
			VALUES(?,?,?)
			ON CONFLICT(session_hash) DO UPDATE SET
			secret=excluded.secret,expires=excluded.expires`,
			fingerprint, secret, now.Add(10*time.Minute).Unix(),
		)
		if err != nil {
			http.Error(w, "Unable to initialize setup.", 503)
			return
		}

		p.TOTPSecret = secret
		query := url.Values{
			"secret":    {secret},
			"issuer":    {"Gigabyte Grove Open Telemetry"},
			"algorithm": {"SHA1"},
			"digits":    {"6"},
			"period":    {"30"},
		}
		p.TOTPURI = "otpauth://totp/Gigabyte%20Grove%20Open%20Telemetry:admin?" +
			query.Encode()

		a.render(w, "security", p)

	case "enable":
		if enabled {
			http.Error(w, "Two-factor authentication is already enabled.", 409)
			return
		}

		var secret string
		err := a.db.QueryRow(`
			SELECT secret FROM admin_totp_pending
			WHERE session_hash=? AND expires>?`,
			fingerprint, now.Unix(),
		).Scan(&secret)

		if err != nil {
			http.Error(w, "Setup expired. Start setup again.", 409)
			return
		}

		step, valid := matchingTOTPStep(
			secret,
			strings.TrimSpace(r.PostForm.Get("code")),
			now,
			-1,
		)
		if !valid {
			a.authFailures++
			http.Error(w, "Incorrect authenticator code. Restart setup and retry.", 403)
			return
		}

		codes, err := newRecoveryCodes()
		if err != nil {
			http.Error(w, "Unable to generate recovery codes.", 503)
			return
		}

		tx, err := a.db.Begin()
		if err != nil {
			http.Error(w, "Security settings unavailable.", 503)
			return
		}
		defer tx.Rollback()

		if _, err = tx.Exec(
			"INSERT INTO admin_totp(id,secret,last_step) VALUES(1,?,?)",
			secret, step,
		); err != nil {
			http.Error(w, "Unable to enable two-factor authentication.", 503)
			return
		}

		if _, err = tx.Exec("DELETE FROM admin_recovery"); err != nil {
			http.Error(w, "Unable to save recovery codes.", 503)
			return
		}

		for _, code := range codes {
			if _, err = tx.Exec(
				"INSERT INTO admin_recovery(hash) VALUES(?)",
				recoveryHash(code),
			); err != nil {
				http.Error(w, "Unable to save recovery codes.", 503)
				return
			}
		}

		if _, err = tx.Exec("DELETE FROM admin_totp_pending"); err != nil {
			http.Error(w, "Unable to finalize setup.", 503)
			return
		}

		if err = tx.Commit(); err != nil {
			http.Error(w, "Unable to finalize setup.", 503)
			return
		}

		a.revokeSessions()
		setAdminCookie(w, r, "", -1)

		p.CSRF = ""
		p.TOTPEnabled = true
		p.RecoveryCodes = codes
		p.RecoveryRemaining = len(codes)
		p.Notice = "Two-factor authentication enabled. Save these recovery codes before signing in again."
		a.render(w, "security", p)

	case "disable":
		if !enabled {
			http.Redirect(w, r, "/admin/security", 303)
			return
		}

		valid, err := a.verifySecondFactor(r.PostForm.Get("code"))
		if err != nil {
			http.Error(w, "Security settings unavailable.", 503)
			return
		}
		if !valid {
			a.authFailures++
			http.Error(w, "Incorrect authenticator or recovery code.", 403)
			return
		}

		if err = resetTOTP(a.db); err != nil {
			http.Error(w, "Unable to disable two-factor authentication.", 503)
			return
		}

		a.revokeSessions()
		setAdminCookie(w, r, "", -1)
		http.Redirect(w, r, "/admin/login", 303)

	case "revoke":
		a.revokeSessions()
		setAdminCookie(w, r, "", -1)
		http.Redirect(w, r, "/admin/login", 303)

	default:
		http.Error(w, "Invalid security action.", 400)
	}
}

func resetTOTP(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, table := range []string{
		"admin_totp",
		"admin_recovery",
		"admin_totp_pending",
	} {
		if _, err = tx.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}
	return tx.Commit()
}
