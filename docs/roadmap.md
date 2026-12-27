# Architecture and rollout

## Current release

Open Telemetry 0.1.0 is a single Go application container with embedded SQLite, persistent /data, public informational pages, private ID lookup/export, report ingestion, deletion, product registration/activation, private administration, and optional aggregate public statistics. No database sidecar or tracking provider.

Official brand: https://gigabytegrove.com. Infrastructure: https://telemetry.gigabytegrove.net. The locally bundled logo and favicon come from the actual official website. The visual design follows its dark theme, gold #D4AF37, deep black #050506 and system typography.

## Rollout

1. Deploy the first standalone release.
2. Verify proxy and upstream infrastructure logging, backups, restore, retention, public access and administration.
3. Finalize product-specific reporting and applicable consent policies.
4. Publish advance notices and qualify the first client (Tapo Local is the proposed first integration).
5. Enable only approved products, release clients through normal channels, and verify the portal against the transmitted data.

Future improvements: aggregate historical trend snapshots, UI-controlled backup and restore, optional per-product configurable retention, client libraries, and in-app policy/record links. These are not claimed as implemented in this release.

Public statistics show currently retained counts and active-version distribution. They do not represent lifetime installations or distinct people.
