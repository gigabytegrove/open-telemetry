package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const passwordRounds = 600000
const passwordPrefix = "pbkdf2-sha256$600000$"

type adminCredential struct {
	hash [32]byte
	salt []byte
}

func parseAdminCredential(raw string) (adminCredential, error) {
	var c adminCredential
	if !strings.HasPrefix(raw, "pbkdf2-") {
		if len(raw) < 24 {
			return c, errors.New("invalid bootstrap password")
		}
		c.hash = sha256.Sum256([]byte(raw))
		return c, nil
	}
	if !strings.HasPrefix(raw, passwordPrefix) {
		return c, errors.New("unsupported credential format")
	}
	parts := strings.Split(strings.TrimPrefix(raw, passwordPrefix), "$")
	if len(parts) != 2 {
		return c, errors.New("invalid credential")
	}
	salt, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil || len(salt) != 16 {
		return c, errors.New("invalid salt")
	}
	h, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil || len(h) != 32 {
		return c, errors.New("invalid verifier")
	}
	c.salt = salt
	copy(c.hash[:], h)
	return c, nil
}
func (c adminCredential) verify(password string) bool {
	if len(password) > 256 {
		return false
	}
	if c.salt == nil {
		h := sha256.Sum256([]byte(password))
		return subtle.ConstantTimeCompare(h[:], c.hash[:]) == 1
	}
	h, e := pbkdf2.Key(sha256.New, password, c.salt, passwordRounds, 32)
	return e == nil && subtle.ConstantTimeCompare(h, c.hash[:]) == 1
}
func validatePassword(p string) error {
	if len(p) < 12 || len(p) > 256 || strings.ContainsAny(p, "\r\n\x00") {
		return errors.New("Choose a password of 12–256 bytes without line breaks or NUL characters.")
	}
	return nil
}
func writeAdminCredential(path, password string) (adminCredential, error) {
	var c adminCredential
	if e := validatePassword(password); e != nil {
		return c, e
	}
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return c, e
	}
	hash, e := pbkdf2.Key(sha256.New, password, salt, passwordRounds, 32)
	if e != nil {
		return c, e
	}
	raw := passwordPrefix + base64.RawURLEncoding.EncodeToString(salt) + "$" + base64.RawURLEncoding.EncodeToString(hash)
	f, e := os.CreateTemp(filepath.Dir(path), ".admin-password-")
	if e != nil {
		return c, e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0400); e == nil {
		_, e = io.WriteString(f, raw+"\n")
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return c, e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return c, e
	}
	return parseAdminCredential(raw)
}
func (a *app) passwordSettings(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}
	a.render(w, "password", page{Title: "Administrator password", Current: "admin-password", CSRF: a.sessionCSRF(r)})
}
func (a *app) changePassword(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || !a.validCSRF(r) {
		http.Error(w, "Invalid form", 403)
		return
	}
	p := page{Title: "Administrator password", Current: "admin-password", CSRF: a.sessionCSRF(r)}
	fail := func(message string) { p.Error = message; a.render(w, "password", p) }
	next := r.PostForm.Get("new_password")
	if e := validatePassword(next); e != nil {
		fail(e.Error())
		return
	}
	if next != r.PostForm.Get("confirm_password") {
		fail("The new passwords do not match.")
		return
	}
	a.passwordMu.Lock()
	defer a.passwordMu.Unlock()
	if !a.password.verify(r.PostForm.Get("current_password")) {
		fail("The current password is incorrect.")
		return
	}
	if a.passwordFile == "" {
		fail("Password changes are unavailable in this configuration.")
		return
	}
	c, e := writeAdminCredential(a.passwordFile, next)
	if e != nil {
		fail("The new credential could not be saved. Your existing password remains active.")
		return
	}
	a.password = c
	a.authFailures = 0
	a.revokeSessions()
	setAdminCookie(w, r, "", -1)
	p.Notice = "Your password has been changed. All sessions have been revoked. Sign in with your new password."
	a.render(w, "password", p)
}
func (a *app) authenticate(username, password string, provided bool) (bool, bool) {
	a.passwordMu.Lock()
	defer a.passwordMu.Unlock()
	if time.Since(a.authWindow) >= time.Minute {
		a.authWindow = time.Now()
		a.authFailures = 0
	}
	if a.authFailures >= 12 {
		return false, true
	}
	if !provided {
		return false, false
	}
	if username != "admin" || !a.password.verify(password) {
		a.authFailures++
		return false, false
	}
	return true, false
}
func resetAdminPassword(path string) error {
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 259))
	if e != nil {
		return e
	}
	p := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if _, e = writeAdminCredential(path, p); e != nil {
		return e
	}
	fmt.Println("Administrator credential updated. Restart the running service before signing in.")
	return nil
}
