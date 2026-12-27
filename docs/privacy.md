# Privacy and retention

## Purpose

Gigabyte Grove uses Open Telemetry to measure reporting installations, software version adoption and compatibility needs. The service is not intended to measure individual behavior or track people. One installation may be used by many people and one person may operate many installations.

## Retained data

The basic report has the product slug, version and a random product-specific installation ID. The server records the acceptance timestamp in UTC. HA integrations supply their HA version. The API accepts optional device totals and counts by model for Tapo Local only. Optional statistics require separate affirmative permission.

The server also retains a SHA-256 verifier of a random write token for authentication; it does not store that token in readable form. The ID acts as a private read capability: anyone possessing it can view the associated records. Identifiers are pseudonymous and can link successive reports for one installation; they are not a guarantee of anonymity.

## Excluded information

The reporting schema does not have fields for personal identities, account information, email addresses, network or device addresses, hostnames, serial numbers, credentials, device names, entity states, automation activity, messages, files or application contents. Unknown JSON fields are rejected; allowed values are format validated. Clients must not encode private information into allowed fields.

IP addresses are visible during network transport. The application does not store source IP addresses or raw request access logs. Infrastructure operators must independently audit the reverse proxy, firewall, CDN (if present) and other upstream logging. The portal does not use third-party tracking scripts.

## Retention

The operator configures a 30–365 day retention window (default 365). At startup and approximately hourly, the service deletes basic reports older than that window and entire installations whose last contact falls outside it. Cleanup is periodic, not necessarily instantaneous.

Optional device statistics are stored as the latest snapshot only. A successful subsequent report omitting the optional object removes that snapshot; no history of household device inventories is retained.

Authenticated deletion removes the installation, its retained reports and current optional snapshot from the active database. The client can recreate a record if reporting continues using the same ID. Stop further reporting as appropriate before deleting.

Backups may contain older records and verifiers; they require restricted access and separate expiry policies. If a backup is restored, relevant deletions should be reapplied before the restored service is exposed. The application does not control the operator's backup schedule.

## Access, withdrawal and deletion

Use the private read ID to inspect the complete retained reporting history and latest optional statistics, and export JSON from the Transparency Center. Authentication verifiers are excluded from the export. Keep the ID and export private.

Disable optional sharing in the client where supported. The next successful report without device_statistics clears the optional snapshot. If the client cannot connect, deletion or expiration remains necessary to remove server-held data immediately or eventually.

Delete the installation through its client controls where available or use the authenticated API, as documented in [the protocol](protocol.md). The raw write token must stay private.

Contact Gigabyte Grove using its official website (https://gigabytegrove.com) for privacy questions. Never post private identifiers or tokens in public issues.

## Policy

Standard reporting is intended where lawful and permitted; actual consent and distribution requirements are product-specific. Additional statistics require affirmative permission. A server-side product status is not proof of user consent or client rollout, and software functionality must not depend on reporting.

The public source enables inspection of the application's behavior; it cannot independently prove that an infrastructure operator runs the same code or how external logging is configured.
