# Reporting protocol v1

Base URL: https://telemetry.gigabytegrove.net

Clients generate a product-prefixed UUIDv4 (lowercase hexadecimal UUID) and an independent cryptographically random 32-byte write token encoded as unpadded base64url. Persist both across restarts, upgrades and container replacement. Do not derive either from a device or account. Do not expose the write token in public diagnostics or the portal.

## Report

POST /api/v1/reports with Content-Type: application/json and Authorization: Bearer TOKEN.

### Standard application example: Monita

```json
{
  "product": "monita",
  "version": "1.3.5",
  "installation_id": "MON-550e8400-e29b-41d4-a716-446655440000"
}
```

### Home Assistant integration example: HA Probulator

```json
{
  "product": "ha-probulator",
  "version": "1.0.0",
  "installation_id": "HAP-550e8400-e29b-41d4-a716-446655440001",
  "home_assistant_version": "2026.12.0"
}
```

These are illustrative payloads, not claims that either example release reports. Consult the [registered product policies](products.md) for exact prefixes and field permissions.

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

## Field limits and schema behavior

| Field | Validation |
| --- | --- |
| product | Registered slug, lowercase letter followed by 1–39 lowercase letters, digits or hyphens |
| version / home_assistant_version | Digit first; up to 64 characters from letters, digits, dot, plus, underscore and hyphen |
| installation_id | Registered prefix, hyphen and canonical lowercase UUIDv4 |
| device_statistics.total_devices | Integer 0–100,000 |
| device_statistics.models | At most 256 keys; uppercase letters, digits and hyphens, 1–32 characters; positive quantities no greater than 100,000 and equal in sum to total_devices when supplied |

The server accepts JSON only on the reporting/deletion endpoints. Unexpected fields, trailing JSON data, malformed identifiers and invalid product-specific fields produce 400. Product acceptance is managed in administration and a disabled product returns 503 without recording the report. Never send model-count data without affirmative permission.

### Response interpretation

| HTTP | Example error code | Client behavior |
| --- | --- | --- |
| 400 | invalid_report, unknown_product, invalid_product_fields | Correct the data; do not blindly retry |
| 401 | invalid_write_token | Check token generation and local storage |
| 403 | installation_authentication_failed | Preserve the local token and investigate identity mismatch |
| 404 | installation_not_found | No matching deletion record or token; do not expose details |
| 415 | application_json_required | Correct Content-Type |
| 429 | registration_capacity, retry_after_one_second | Back off; apply jitter |
| 503 | reporting_not_enabled, unavailable | Retry later without blocking normal operation |

A global application request limit also returns HTTP 429, with a Retry-After header. It does not rely on persistent IP-based identifiers.

## Client qualification checklist

- Generate one product-specific ID and independent random write token; verify persistence across restart and update.
- Confirm that multiple config entries in a single HA instance do not mint independent reporting IDs for the same integration.
- Confirm the product-specific policy is established before the first request.
- Test basic payload and optional count-only/model-count requests where supported.
- Test withdrawal by sending a report without the optional object and checking the retained JSON.
- Test the user-visible ID against the public portal; never include the write token in diagnostics.
- Test invalid payloads, disabled products, offline mode, request timeout and bounded retry.
- Confirm authenticated deletion removes the record and that disabled reporting does not recreate it.
- Inspect client and upstream logging for IDs, tokens, raw payloads and IP addresses.
- Document the exact information, settings, endpoint and limitations in the client release.
