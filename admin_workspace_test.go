package main

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminWorkspaceNavigation(t *testing.T) {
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

	pages := []struct {
		path  string
		title string
	}{
		{"/admin", "Administration"},
		{"/admin/products", "Software registry"},
		{"/admin/products/register", "Register software"},
		{"/admin/statistics", "Installation statistics"},
		{"/admin/devices", "Device statistics"},
		{"/admin/repositories", "GitHub repository discovery"},
		{"/admin/security", "Administrator security"},
		{"/admin/password", "Administrator password"},
	}

	for _, page := range pages {
		t.Run(page.path, func(t *testing.T) {
			r := httptest.NewRequest("GET", page.path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != 303 {
				t.Fatalf("unauthenticated route returned %d", w.Code)
			}

			r = httptest.NewRequest("GET", page.path, nil)
			attachTestSession(t, a, r, password)
			w = httptest.NewRecorder()
			h.ServeHTTP(w, r)

			body := w.Body.String()

			if w.Code != 200 {
				t.Fatalf("authenticated route returned %d", w.Code)
			}
			if !strings.Contains(body, page.title) {
				t.Fatal("missing page title")
			}
			if !strings.Contains(body, `class="admin-workspace"`) {
				t.Fatal("missing administration workspace")
			}
			if !strings.Contains(body, `aria-label="Administration navigation"`) {
				t.Fatal("missing administration navigation")
			}
			if strings.Contains(body, `aria-label="Main navigation"`) {
				t.Fatal("public navigation leaked into administration")
			}
			if !strings.Contains(body, "</html>") {
				t.Fatal("incomplete template rendering")
			}
		})
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if strings.Contains(w.Body.String(), `class="admin-workspace"`) {
		t.Fatal("administration workspace leaked into public portal")
	}
}
