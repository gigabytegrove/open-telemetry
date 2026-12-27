# Development and rollout

## Architecture

One self-contained Go application container with embedded SQLite, persistent /data, HTTPS reverse proxy, public documentation and transparency portal, private administration and aggregate statistics. Planned image: ghcr.io/gigabytegrove/open-telemetry. No mandatory database sidecar or third-party analytics.

Public brand website: https://gigabytegrove.com. Infrastructure: https://telemetry.gigabytegrove.net.

## Delivery order

1. Publish repository documentation and informational pages with explicit development status.
2. Finalize schemas, consent policies, retention, licensing and privacy contact.
3. Implement reporting API, product administration, authentication, backups and retention.
4. Implement private installation lookup, exact records, export and deletion; publish aggregate statistics with small-cohort protection.
5. Implement reusable clients and qualify offline operation, payloads, logging, persistence, deletion and security using internal installations.
6. Publish advance notices on the main website, participating repositories and appropriate community channels. Proposed notice period: 14 days.
7. Roll out gradually through normal releases after technical and compliance review.

Public pages must not imply that reporting is live before it is. No production collection, client changes or release dates are authorized by this roadmap.

## Public page identity

Editorial public-records style: warm paper #FAF9F5, ink #202820, forest #245B3D, muted green #DDE9DF, gold #A47B35. Accessible typography, keyboard navigation, no external tracking scripts or fonts. Raw data alongside human-readable records is the signature feature.
