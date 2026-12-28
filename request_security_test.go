package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStrictJSONStructure(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		valid bool
	}{
		{"object", `{"version":"1.0.0"}`, true},
		{"nested", `{"devices":{"total":1}}`, true},
		{"array member", `{"values":[1,2,3]}`, true},
		{"duplicate", `{"version":"1","version":"2"}`, false},
		{"ambiguous casing", `{"version":"1","Version":"2"}`, false},
		{"nested duplicate", `{"models":{"A":1,"A":2}}`, false},
		{"escaped duplicate", `{"a":1,"\u0061":2}`, false},
		{"trailing object", `{} {}`, false},
		{"trailing scalar", `{} 1`, false},
		{"array root", `[]`, false},
		{"null root", `null`, false},
		{"malformed", `{"a":`, false},
		{
			"excessive nesting",
			`{"a":` + strings.Repeat("[", 20) +
				"0" + strings.Repeat("]", 20) + "}",
			false,
		},
		{
			"excessive members",
			`{"a":[` + strings.Repeat("0,", 1024) + "0]}",
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateJSONStructure([]byte(tt.body))

			if (err == nil) != tt.valid {
				t.Fatalf(
					"valid=%v, error=%v",
					tt.valid,
					err,
				)
			}
		})
	}
}

func TestStrictJSONMediaType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		status      int
	}{
		{"valid", "application/json", `{"value":"ok"}`, 200},
		{
			"UTF-8",
			"application/json; charset=utf-8",
			`{"value":"ok"}`,
			200,
		},
		{
			"invalid suffix",
			"application/json-invalid",
			`{"value":"ok"}`,
			415,
		},
		{
			"invalid charset",
			"application/json; charset=iso-8859-1",
			`{"value":"ok"}`,
			415,
		},
		{"missing type", "", `{}`, 415},
		{"unknown field", "application/json", `{"unknown":1}`, 400},
		{
			"duplicate",
			"application/json",
			`{"value":"a","value":"b"}`,
			400,
		},
		{
			"oversized",
			"application/json",
			`{"value":"` + strings.Repeat("x", 8192) + `"}`,
			413,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/reports",
				strings.NewReader(tt.body),
			)

			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}

			w := httptest.NewRecorder()

			var target struct {
				Value string `json:"value"`
			}

			valid := readJSON(w, r, &target)

			if valid != (tt.status == 200) ||
				w.Code != tt.status {
				t.Fatalf(
					"valid=%v status=%d expected=%d",
					valid,
					w.Code,
					tt.status,
				)
			}
		})
	}
}

func TestCanonicalWriteToken(t *testing.T) {
	encoded := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	tests := []struct {
		name   string
		values []string
		valid  bool
	}{
		{"canonical", []string{"Bearer " + encoded}, true},
		{"missing", nil, false},
		{"short", []string{"Bearer AAA"}, false},
		{"padding", []string{"Bearer " + encoded + "="}, false},
		{"invalid scheme", []string{"Basic " + encoded}, false},
		{"whitespace", []string{"Bearer  " + encoded}, false},
		{
			"noncanonical",
			[]string{"Bearer " + encoded[:42] + "B"},
			false,
		},
		{
			"duplicate authorization",
			[]string{"Bearer " + encoded, "Bearer " + encoded},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/reports",
				nil,
			)

			for _, value := range tt.values {
				r.Header.Add("Authorization", value)
			}

			_, valid := token(r)

			if valid != tt.valid {
				t.Fatalf("valid=%v expected=%v", valid, tt.valid)
			}
		})
	}
}

func TestCrossSiteMutationProtection(t *testing.T) {
	a := challengeTestApp(t)
	h := a.routes()

	tests := []struct {
		method  string
		path    string
		site    string
		blocked bool
	}{
		{"POST", "/api/v1/reports", "cross-site", true},
		{"DELETE", "/api/v1/installations", "cross-site", true},
		{"POST", "/admin/login", "cross-site", true},
		{"POST", "/lookup", "cross-site", true},
		{"GET", "/", "cross-site", false},
		{"POST", "/api/v1/reports", "", false},
		{"POST", "/admin/login", "same-origin", false},
	}

	for _, tt := range tests {
		r := httptest.NewRequest(tt.method, tt.path, nil)

		if tt.site != "" {
			r.Header.Set("Sec-Fetch-Site", tt.site)
		}

		if rejectCrossSiteMutation(r) != tt.blocked {
			t.Fatalf(
				"%s %s: unexpected mutation decision",
				tt.method,
				tt.path,
			)
		}

		if tt.blocked {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != 403 {
				t.Fatalf(
					"%s %s: expected 403, got %d",
					tt.method,
					tt.path,
					w.Code,
				)
			}
		}
	}
}
