# Product reporting policies

The live Products page at https://telemetry.gigabytegrove.net/products is generated from registered product configuration. It shows the actual product slug, assigned prefix, permitted compatibility/optional fields and whether the server accepts reports.

All newly registered products are disabled. Existing product states are preserved during upgrades. Server-side acceptance is not equivalent to client participation or consent.

| Product | Standard | Additional approved fields |
| --- | --- | --- |
| Tapo Local | Product, version, ID, last contact | HA version; optional device total and model quantities |
| Monita for Home Assistant | Standard | HA version |
| Ho-Smart-HA | Standard | HA version |
| HA Probulator | Standard | HA version |
| HASDR | Standard | HA version |
| Other Gigabyte Grove software | Standard | None |

Additional fields require explicit approval. Only Tapo Local may report optional model counts in the current server implementation. No individual device identification is permitted. A client can share count only, count and aggregate models, or omit the device object entirely; those optional statistics require affirmative permission.

Each HA integration should generate one independent ID per Home Assistant deployment, not one ID per physical managed device or per configuration entry. Consent for Home Assistant's own analytics does not authorize reporting to Gigabyte Grove.

The operator should check applicable requirements, qualify client behavior, document the change and give existing users advance information before enabling collection. Normal software and local control must remain functional when reporting is unavailable.
