# Privacy and retention

Open Telemetry collects installation adoption and compatibility statistics. No third-party tracking system is used. The software remains functional even if reporting fails.

Basic reporting fields: product, version, random installation ID, and server-generated UTC last contact. HA integrations also supply Home Assistant version. Tapo Local can optionally share total managed devices and aggregate model-number quantities, with separate affirmative permission.

The server additionally retains a cryptographic hash of a random per-installation write token for authentication. It never stores the raw token. Installation IDs are pseudonymous and double as private read capabilities; anyone possessing the full identifier can inspect retained data. Do not share identifiers publicly.

The application does not persist IP addresses or raw requests; IPs are visible in transit, and operators must separately audit proxy, firewall and infrastructure logs. No personal identity, device address, serial number, device name, entity state, activity, application contents or credentials are included in reports.

Default retention is 365 days (operator configurable 30–365 days). Basic heartbeat history and inactive installations are deleted according to that window. Optional device data retains only the latest snapshot and is erased when omitted from a subsequent accepted report. Authenticated deletion removes the entire installation and its history. Backup retention is separate and must be configured and disclosed by the operator; restored backups may need deletion requests reapplied before serving.

Users can inspect/export retained reporting data using their installation ID. A separate write credential authorizes deletion. Clients must stop optional reporting immediately after withdrawal. Production consent and distribution policies are product-specific; transparency does not replace legal requirements.

Privacy questions: https://gigabytegrove.com. Do not disclose private installation IDs or write credentials publicly.
