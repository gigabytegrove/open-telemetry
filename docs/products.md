# Product reporting policies

The live [software directory](https://telemetry.gigabytegrove.net/products) is generated from administrative public-listing settings. It shows the product slug, assigned prefix, permitted compatibility/optional fields and server acceptance status for explicitly listed products. The private registry and GitHub repository inventory are not published.

## Standard and optional fields

| Product type | Standard fields | Additional approved fields |
| --- | --- | --- |
| Self-hosted applications and infrastructure tools | Product, version, random installation ID, server-recorded last contact | None |
| Home Assistant integrations | Standard | Home Assistant version |
| Tapo Local | Standard | HA version; optional device total and model quantities |

Additional fields require explicit approval. Only Tapo Local currently has a built-in optional device-count policy. No individual device identification is permitted. A client can share count only, count and aggregate models, or omit the device object entirely; those optional statistics require affirmative permission.

Each HA integration should generate one independent ID per Home Assistant deployment, not one ID per physical managed device or configuration entry. Consent for Home Assistant's own analytics does not authorize reporting to Gigabyte Grove.

## Independent controls

GitHub repository discovery, registration, public directory visibility and API acceptance are distinct. New imported and manually registered products begin hidden and disabled. An administrator can list a registered product publicly without accepting reports, or accept reports for a product that remains unlisted. Unlisted products are excluded from public aggregate statistics; authorized lookup by a specific installation identifier remains available to that installation's operator.

The operator should establish applicable requirements, qualify client behavior, document the change and notify existing users before enabling collection. Normal software and local control must remain functional when reporting is unavailable.
