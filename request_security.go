package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const maximumJSONDepth = 16
const maximumJSONMembers = 1024
const maximumJSONBytes = 8192

// Limits concurrent expensive public API requests without
// retaining client addresses or other client identifiers.
const maximumConcurrentAPIRequests = 32

func strictJSON(
	w http.ResponseWriter,
	r *http.Request,
	target any,
) bool {
	values := r.Header.Values("Content-Type")

	if len(values) != 1 {
		problem(w, 415, "application_json_required")
		return false
	}

	mediaType, params, err := mime.ParseMediaType(values[0])

	if err != nil || mediaType != "application/json" {
		problem(w, 415, "application_json_required")
		return false
	}

	for key, value := range params {
		if key != "charset" ||
			!strings.EqualFold(value, "utf-8") {
			problem(w, 415, "unsupported_media_type")
			return false
		}
	}

	if encoding := r.Header.Get("Content-Encoding"); encoding != "" &&
		!strings.EqualFold(encoding, "identity") {
		problem(w, 415, "unsupported_content_encoding")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, maximumJSONBytes)

	raw, err := io.ReadAll(r.Body)

	if err != nil {
		var limit *http.MaxBytesError

		if errors.As(err, &limit) {
			problem(w, 413, "payload_too_large")
		} else {
			problem(w, 400, "invalid_payload")
		}

		return false
	}

	if err := validateJSONStructure(raw); err != nil {
		problem(w, 400, "invalid_payload")
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if decoder.Decode(target) != nil ||
		decoder.Decode(new(any)) != io.EOF {
		problem(w, 400, "invalid_payload")
		return false
	}

	return true
}

func validateJSONStructure(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	first, err := decoder.Token()

	if err != nil || first != json.Delim('{') {
		return errors.New("expected JSON object")
	}

	members := 0

	if err := validateJSONContainer(
		decoder,
		json.Delim('{'),
		1,
		&members,
	); err != nil {
		return err
	}

	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("unexpected trailing JSON")
	}

	return nil
}

func validateJSONContainer(
	decoder *json.Decoder,
	delimiter json.Delim,
	depth int,
	members *int,
) error {
	if depth > maximumJSONDepth {
		return errors.New("JSON nesting limit exceeded")
	}

	seen := make(map[string]struct{})

	for decoder.More() {
		*members = *members + 1

		if *members > maximumJSONMembers {
			return errors.New("JSON member limit exceeded")
		}

		if delimiter == '{' {
			token, err := decoder.Token()

			if err != nil {
				return err
			}

			key, ok := token.(string)

			if !ok {
				return errors.New("invalid object key")
			}

			// Go's JSON struct decoder accepts case-insensitive
			// field names. Reject ambiguous casing as well.
			normalized := strings.ToLower(key)

			if _, exists := seen[normalized]; exists {
				return errors.New("duplicate object key")
			}

			seen[normalized] = struct{}{}
		}

		token, err := decoder.Token()

		if err != nil {
			return err
		}

		if nested, ok := token.(json.Delim); ok {
			if nested != '{' && nested != '[' {
				return errors.New("invalid JSON delimiter")
			}

			if err := validateJSONContainer(
				decoder,
				nested,
				depth+1,
				members,
			); err != nil {
				return err
			}
		}
	}

	closing, err := decoder.Token()

	if err != nil {
		return err
	}

	expected := json.Delim('}')

	if delimiter == '[' {
		expected = json.Delim(']')
	}

	if closing != expected {
		return errors.New("invalid closing delimiter")
	}

	return nil
}

func rejectCrossSiteMutation(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}

	// Native telemetry clients generally do not send
	// browser Fetch Metadata headers.
	return strings.EqualFold(
		strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")),
		"cross-site",
	)
}
