# Product reporting policies

The live Products page at https://telemetry.gigabytegrove.net/products is generated from registered product configuration. It shows the actual product slug, assigned prefix, permitted compatibility/optional fields and whether the server accepts reports.

All newly registered products are disabled. Existing product states are preserved during upgrades. Server-side acceptance is not equivalent to client participation or consent.

The standard fields for every registered product are product slug, installed version, random installation ID and server-recorded last contact.

| Product | Registered slug | Prefix | Additional approved fields |
| --- | --- | --- | --- |
| Monita | monita | MON | None |
| Calden | calden | CAL | None |
| RecipeCove | recipecove | RCP | None |
| YayMo | yaymo | YMO | None |
| Zero1NAS | zero1nas | Z1N | None |
| Zero1Connect | zero1connect | Z1C | None |
| SimpleSCP | simplescp | SCP | None |
| NPM Improved | npm-improved | NPM | None |
| OS Central | os-central | OSC | None |
| Tapo Local | tapo-local | TPL | HA version; optional device total and model quantities |
| Monita for Home Assistant | monita-ha | MHA | HA version |
| Ho-Smart-HA | ho-smart-ha | HSH | HA version |
| HA Probulator | ha-probulator | HAP | HA version |
| HASDR | hasdr | SDR | HA version |

### Other public Gigabyte Grove projects

ADSB1090, GOES Processor for Linux, Zero1Local, Zero1Local for iX2, Zero1Desktop, Syncria, Beacon, SpamGate, VS Code SiteDock, Carrier SmartHome for Home Assistant, HA SafeConnect, React Health for Home Assistant, Pring Location and AdGuard Cluster Manager are also part of the portfolio. They do not have separate registered policies in this release. A future registration must define the approved fields and unique prefix before client reporting; inclusion in the portfolio does not establish consent or reporting support.

Additional fields require explicit approval. Only Tapo Local may report optional model counts in the current server implementation. No individual device identification is permitted. A client can share count only, count and aggregate models, or omit the device object entirely; those optional statistics require affirmative permission.

Each HA integration should generate one independent ID per Home Assistant deployment, not one ID per physical managed device or per configuration entry. Consent for Home Assistant's own analytics does not authorize reporting to Gigabyte Grove.

The operator should check applicable requirements, qualify client behavior, document the change and give existing users advance information before enabling collection. Normal software and local control must remain functional when reporting is unavailable.
