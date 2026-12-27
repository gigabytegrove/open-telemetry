# Gigabyte Grove Open Telemetry

**Your installation. Your records.**

Open Telemetry is a planned first-party installation reporting and transparency service for Gigabyte Grove software. Its purpose is to understand active installation counts, software version adoption and compatibility needs, not individual behavior.

**Status: planning and public documentation.** This repository initialization does not activate reporting or change any existing application.

## Proposed reporting

| Field | Purpose |
| --- | --- |
| Product name | Identify the software |
| Installed version | Measure release adoption |
| Random product-specific installation ID | Deduplicate installations |
| Last contact (server UTC timestamp) | Measure active installations |
| Home Assistant version (HA integrations only) | Compatibility planning |

Optional Tapo Local device counts and model-number quantities require separate affirmative permission. No device names, addresses, serial numbers, credentials, states or activity are intended to be collected. IP addresses are necessarily visible during network transport but must not be retained by the reporting infrastructure.

Basic reporting is intended to be standard where lawful and permitted; consent and distribution requirements take precedence. Final product policies remain under review. Software must work normally offline and when reporting fails.

## Transparency

The planned Transparency Center will show each operator the exact retained records, reporting history and exportable JSON for their installation. Applications will expose their identifier and outgoing payload and response. Individual records will not be publicly browsable. Public statistics will be aggregate only.

## Public documentation

- [Public information and FAQ](docs/index.md)
- [Proposed privacy and retention policy](docs/privacy.md)
- [Reporting specification](docs/protocol.md)
- [Product policies](docs/products.md)
- [Rollout and architecture](docs/roadmap.md)

Official website: https://gigabytegrove.com

Planned service: https://telemetry.gigabytegrove.net

The service is intended to be open source, self-hosted by Gigabyte Grove, and packaged as one Go application container with an embedded database. Licensing and final deployment configuration are pending.

Feedback is welcome through this repository. Do not post installation identifiers, credentials or private device information in public issues.
