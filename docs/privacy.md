# Proposed privacy and retention policy

Status: proposal, not a statement of an operating service or a legal compliance certification.

Gigabyte Grove intends to operate the reporting service itself for installation adoption and compatibility planning. No third-party analytics providers are planned.

## Data boundaries

Standard fields: product, version, random installation identifier and server-generated UTC last contact. HA integrations additionally propose Home Assistant version. Optional device statistics are limited to counts and model-number quantities, with separate affirmative permission.

Do not collect application contents, user identities, hostnames, device names, network addresses, MAC addresses, serial numbers, credentials, entity states or activity. IP addresses are visible to network infrastructure during transport; application, proxy and infrastructure logging must be configured and verified not to retain reporting IPs or raw request bodies.

## Proposed retention

Basic report history: rolling 365 days. Inactive installation records: removal after 365 days without contact. Optional device statistics: latest snapshot only, removed upon receipt of withdrawal or deletion request. Non-identifying aggregates may be retained indefinitely. These periods remain subject to approval and review. Backup expiration and deletion propagation must be documented before launch.

## Access and control

Operators will be able to inspect and export all retained installation data and request deletion. A random ID is visible in the application; private lookup and deletion must use appropriate proof of control, particularly for device inventories. Reporting credentials are separate and must never appear in exports. Public statistics must not expose individual records or rare identifying combinations.

Consent requirements take precedence over the intended standard reporting policy. Optional data is disabled by default. Withdrawal stops optional reporting immediately on the client; server deletion occurs when the request reaches the service. No functionality depends on reporting.

Privacy contact and applicable legal notices must be finalized before production collection. Public repository feedback must not contain private installation records.
