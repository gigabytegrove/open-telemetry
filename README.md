# Gigabyte Grove Open Telemetry

**Your installation. Your records.**

A first-party installation reporting and transparency service for Gigabyte Grove software. Installation counts measure reported deployments, not individuals. The service consists of a single Go application, embedded SQLite, public Transparency Center, and private administration.

- Official site: https://gigabytegrove.com
- Transparency Center: https://telemetry.gigabytegrove.net
- Version: 0.1.0

## Reporting boundaries

| Field | Purpose |
| --- | --- |
| Product | Identify the software |
| Installed version | Release adoption |
| Random product-prefixed UUIDv4 | Distinguish installations |
| Server UTC last contact | Count active installs |
| Home Assistant version | HA integration compatibility |
| Optional Tapo Local total and model quantities | Opt-in compatibility statistics |

No source IP persistence, raw request logs, third-party analytics, individual device identification, activity, or application contents. A hash of an independent write token is retained solely for authentication. The visible installation ID is a private read capability; anyone who knows it can inspect and export the record.

Products are registered but **disabled by default**. Enabling server-side acceptance does not modify software or establish user consent. Applicable legal and distribution policies must be reviewed before releasing reporting clients. Optional statistics require affirmative permission. Offline functionality must be unaffected.

## Deploy

Docker image: `ghcr.io/gigabytegrove/open-telemetry:0.1.0`. Container listens on TCP 8796 and stores its database and administrator password file under /data. Run as UID/GID 10001. Use HTTPS at a trusted reverse proxy; verify access and error logging there and in upstream infrastructure before collection.

For the existing Gigabyte Grove dockeradm deployment:

```bash
git -C /root/builds/open-telemetry/source pull --ff-only origin main
bash /root/builds/open-telemetry/source/deploy/install.sh
```

The script pulls the versioned image (or builds from the current checkout if unavailable), creates a strong local administrator password, backs up any existing database, preserves the prior website container for rollback, and checks the new service. Retrieve the admin password only from the local /data/admin-password file; visit /admin over HTTPS with username admin. Do not expose the password publicly.

For other deployments, build with `docker build -t open-telemetry:0.1.0 .`. Create a host data directory owned by UID/GID 10001 with mode 0700; put a random password of at least 24 characters in admin-password (mode 0400, owner 10001). Bind to your internal address and connect your HTTPS reverse proxy.

Configuration:
- TELEMETRY_DATA: /data
- TELEMETRY_ADMIN_PASSWORD_FILE: /data/admin-password
- TELEMETRY_LISTEN: :8796
- TELEMETRY_RETENTION_DAYS: 365 (30–365)
- TELEMETRY_PUBLIC_STATS: false

Admin dashboard: /admin. New products register disabled; optional fields remain explicitly approved in code. Backups: use the binary's `backup /path/to/new-backup.db` command with a private writable destination. Backups contain authentication hashes and reporting records; restrict access and establish expiration. Restore only with the service stopped.

## Documentation

- [Public overview](docs/index.md)
- [Privacy and retention](docs/privacy.md)
- [Reporting protocol](docs/protocol.md)
- [Product policies](docs/products.md)
- [Architecture and roadmap](docs/roadmap.md)
- [Release changes](CHANGELOG.md)

The official logo and favicon are sourced from GigabyteGrove.com and included locally. No external fonts, analytics scripts or image requests.
