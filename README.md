# Gigabyte Grove Open Telemetry

Open Telemetry is the first-party installation reporting service for Gigabyte Grove software. It exists to answer practical maintenance questions: how many installations remain active, which releases are in use, and which compatibility targets should be prioritized. It is not an activity tracker, advertising service or count of individual people.

**Transparency Center:** https://telemetry.gigabytegrove.net
**Gigabyte Grove:** https://gigabytegrove.com

## What this service does

- Accepts narrowly defined, versioned installation reports from registered products.
- Maintains individual installation history within an operator-configured retention window.
- Exposes those records by the installation's private read ID, with JSON export.
- Allows an installation to update or delete its own records using a separate random write token.
- Provides private product management, version statistics and optional device-model totals.
- Can display aggregate public adoption statistics without publishing individual record identifiers.

All of this runs in one Go application with an embedded SQLite database. No database sidecar or third-party analytics provider is required. The web interface, the API and the administrative pages share the same database.

## Software portfolio

Open Telemetry is intended to serve the Gigabyte Grove portfolio rather than a single integration. Registered policies currently cover:

- **Self-hosted applications:** Monita, Calden, RecipeCove and YayMo.
- **Infrastructure and system tools:** Zero1NAS, Zero1Connect, SimpleSCP, NPM Improved and OS Central.
- **Home Assistant integrations:** Tapo Local, Monita for Home Assistant, Ho-Smart-HA, HA Probulator and HASDR.

Projects such as ADSB1090, Zero1Local, Zero1Desktop, Syncria, Beacon and SpamGate belong to the broader Gigabyte Grove portfolio; a project or companion application without a registered policy is not currently authorized to submit reports. The [software directory](https://telemetry.gigabytegrove.net/products) distinguishes registered products from other public projects. See [product reporting policies](docs/products.md) for the full list of currently assigned prefixes and field permissions.

## Information collected

| Field | Scope | Reason |
| --- | --- | --- |
| Product slug | Standard | Identify the product |
| Installed version | Standard | Understand releases in use |
| Random product-prefixed UUIDv4 | Standard | Distinguish installations across updates |
| UTC last contact | Server-generated | Measure recent activity |
| Home Assistant version | HA integrations only | Maintain integration compatibility |
| Device total and model quantities | Optional, Tapo Local | Prioritize device compatibility work |

The service additionally stores the SHA-256 verifier of an independently generated 32-byte write credential. This credential is necessary to prevent somebody who knows an installation's read ID from modifying its record. The raw write token is never retained.

No user names, email addresses, hardware identifiers, IP or MAC addresses, hostnames, credentials, states, device names, application contents or activity histories are part of the reporting schema. Network infrastructure necessarily sees IP addresses in transit. The application does not persist source IPs or log raw requests; deployment operators must audit proxy and upstream logging separately.

## Reporting policies

A newly registered product is disabled at the server. Enabling its API acceptance does not enable reporting in client software, establish consent, or override platform requirements. Standard reporting is intended where lawful and permitted; optional statistics require affirmative permission. Client-specific settings and requirements must be disclosed in the release.

Reporting must be independent of software functionality: a service outage or isolated network must not prevent software startup, local control or normal use.

## For installation operators

Find the product-specific installation ID in a reporting-enabled client's reporting/About settings or its documented equivalent. Visit https://telemetry.gigabytegrove.net and use the record lookup. The ID is a private read capability; do not post it publicly. The JSON export shows retained basic reports and the latest optional statistics, not the write-token verifier.

If you wish to remove the record, use the client's deletion function where implemented or the authenticated API. Stop further reporting as appropriate, otherwise a later report can recreate the record. The [privacy guide](docs/privacy.md) explains retention, withdrawal and backup limitations.

## For developers

Read the [reporting protocol](docs/protocol.md) before implementing a client. Use an independently generated UUID and write token, persist both across upgrades, send only approved fields, handle unsuccessful reports without impeding software, and document the exact policy in the client release.

## Build and deploy

Gigabyte Grove builds and publishes Open Telemetry on dockeradm, inside temporary build containers. GitHub hosts source and release artifacts; no GitHub Actions workflow is used.

```bash
git -C /root/builds/open-telemetry/source pull --ff-only origin main
bash /root/builds/open-telemetry/source/deploy/release.sh
bash /root/builds/open-telemetry/source/deploy/install.sh
```

The release script runs Go tests and vet, builds Linux AMD64 and ARM64 binaries with checksums, publishes a multi-architecture GHCR image, and creates the corresponding GitHub release. The deployment script preserves the previous container, backs up an existing SQLite database, and verifies the public pages. Existing reporting data and product settings are preserved.

Image: `ghcr.io/gigabytegrove/open-telemetry:0.1.2`. Persistent data: `/data`. Container TCP port: 8796. Run as UID/GID 10001. Use a trusted HTTPS reverse proxy, not direct Internet exposure of the plain HTTP backend.

## Administration

Visit `/admin` over HTTPS and authenticate as `admin`. The initial deployment generates a strong local bootstrap password in `/data/admin-password`. To select your own password, use **Change administrator password** in the dashboard. Provide the current password and confirm a new unique password of at least 12 bytes (a longer passphrase is recommended). The password takes effect immediately and persists across restarts; the file now contains a salted PBKDF2-SHA256 verifier rather than readable credentials. Do not attempt to retrieve a changed password by printing that file.

If credentials are lost, follow the [administrator recovery procedure](docs/administration.md). Do not change the data directory or delete the database to reset the password.

| Setting | Default |
| --- | --- |
| TELEMETRY_DATA | /data |
| TELEMETRY_ADMIN_PASSWORD_FILE | /data/admin-password |
| TELEMETRY_LISTEN | :8796 |
| TELEMETRY_RETENTION_DAYS | 365 (range 30–365) |
| TELEMETRY_PUBLIC_STATS | false |

## Documentation

- [Public overview](docs/index.md)
- [Privacy and retention](docs/privacy.md)
- [Product reporting policies](docs/products.md)
- [API reference and client qualification](docs/protocol.md)
- [Administrator operations and password recovery](docs/administration.md)
- [Architecture and rollout](docs/roadmap.md)
- [Release history](CHANGELOG.md)

The official Gigabyte Grove logo and favicon are bundled locally. The portal loads no remote fonts, image requests or analytics scripts.
