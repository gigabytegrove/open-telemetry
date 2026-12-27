# Proposed reporting protocol v1

Planned endpoint: POST https://telemetry.gigabytegrove.net/api/v1/reports

HTTPS only. Example payload (fictional):

```json
{
  "product": "tapo-local",
  "version": "0.8.5",
  "installation_id": "TPL-550e8400-e29b-41d4-a716-446655440000",
  "home_assistant_version": "2026.12.0"
}
```

The server assigns last_contact in UTC upon successful acceptance. The product prefix identifies software, not a person or device. The UUID is cryptographically random and persisted across upgrades and restarts. Count one installation per product per HA instance, not per config entry.

Optional device_statistics contains total_devices and, with separate model permission, a map of model numbers to nonnegative quantities. No per-device identifiers. Reject unknown fields, invalid versions, mismatched prefixes, oversized bodies and unapproved optional fields. Define strict schemas per product before implementation.

Report on first eligible startup, version change and approximately every 24 hours, with jitter, timeouts and bounded backoff. Never block startup or normal operation. No alternate endpoints to bypass blocking. Consent must be established before any report where required.

Use separate per-installation write credentials and authenticated private record access; enrollment, rotation, deletion and replay protection must be specified before production. No shared embedded secrets. Rate limit requests without persistent IP logging. Do not log raw payloads or credentials.

Clients display the actual outgoing payload, last response, installation ID and reporting status. The portal exports all retained records, not a curated subset. No endpoint is implemented by this document.
