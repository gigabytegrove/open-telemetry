# Reporting protocol v1

Base URL: https://telemetry.gigabytegrove.net

Clients generate a product-prefixed UUIDv4 (lowercase hexadecimal UUID) and an independent cryptographically random 32-byte write token encoded as unpadded base64url. Persist both across restarts, upgrades and container replacement. Do not derive either from a device or account. Do not expose the write token in public diagnostics or the portal.

## Report

POST /api/v1/reports with Content-Type: application/json and Authorization: Bearer TOKEN.

```json
{
  "product": "tapo-local",
  "version": "0.8.5",
  "installation_id": "TPL-550e8400-e29b-41d4-a716-446655440000",
  "home_assistant_version": "2026.12.0"
}
```

The first accepted report binds the identifier to a hash of the token; subsequent reports require that token. A product must be explicitly enabled by the administrator. HA integrations must supply their HA version; other products must omit it. Product name is the registered slug, version begins with a digit and is at most 64 characters using letters, digits, dot, plus, underscore or hyphen.

Optional Tapo Local statistics, with separate opt-in:

```json
{
  "total_devices": 3,
  "models": {"KS200": 2, "DL100": 1}
}
```

Place this in device_statistics. The model map may be omitted for counts-only permission; when supplied quantities must sum to total_devices. Only the latest snapshot is retained. Omit device_statistics to withdraw previously shared optional data.

Response HTTP 200:
```json
{"accepted":true,"last_contact":"2026-12-27T17:00:00Z"}
```

Identical submissions within one hour return the previous timestamp with deduplicated: true. Reports with changed versions or optional values can be accepted immediately, except same-second writes must retry. Report on first eligible startup, version change and approximately every 24 hours with jitter; enforce network timeouts and bounded backoff. Never impede normal operation. Do not send reports until any required consent has been established.

400 invalid payload; 401 invalid token; 403 wrong token; 415 wrong media type; 429 capacity/rate limit; 503 product disabled or service unavailable. Unknown fields are rejected. Maximum request body 8192 bytes. The application has global request and enrollment limits; it does not log or retain IP addresses.

## Delete

DELETE /api/v1/installations with the same authorization header, JSON media type and body containing only installation_id. Returns HTTP 200 {"deleted":true}, or 404 for missing record or wrong token. Deletes basic history and the latest optional snapshot. If reporting resumes using the same identifier, a new record can be created.

## Transparency portal

The visible installation ID is a read capability. POST /lookup accepts form-encoded installation_id and optional action=export to return a JSON download. No ID in URL, no record browsing. Public statistics are aggregate only and disabled by default. No raw request logging; upstream proxy configuration must be audited separately.
