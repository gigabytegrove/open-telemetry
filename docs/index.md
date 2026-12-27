# Open Telemetry: installation reporting at Gigabyte Grove

We build software that people can operate on their own servers, Home Assistant installations, computers and devices. Downloads are useful, but frequently repeated builds and upgrades make them an unreliable picture of real adoption. A release may be downloaded once and remain deployed for years.

Open Telemetry is a separate, first-party service designed to answer those questions using a narrow installation reporting contract. The core fields are product, installed version, random installation identifier and server-recorded last contact. Home Assistant integrations add the HA version; Tapo Local can optionally report device count and quantities by model.

## Look up your own installation

1. Find the installation identifier in a reporting-enabled version of the application. Check that application's documentation for where it is displayed.
2. Open https://telemetry.gigabytegrove.net.
3. Enter the full product-prefixed identifier. Never send the write credential to the lookup form.
4. Inspect the timestamp and version history, and any latest optional device snapshot. Export JSON if you need a local copy.

A record may not exist if reporting has not been implemented or enabled for that product, the installation has never sent a successful report, it was deleted, or retention cleanup has removed it. The complete identifier grants read access to that installation, so keep it private. It is not an account login and cannot modify a record.

## Which products participate?

The registered software spans self-hosted applications (Monita, Calden, RecipeCove and YayMo), system and infrastructure tools (Zero1NAS, Zero1Connect, SimpleSCP, NPM Improved and OS Central), and Home Assistant integrations (Tapo Local, Monita for Home Assistant, Ho-Smart-HA, HA Probulator and HASDR).

For Monita, Calden, RecipeCove or YayMo, the standard report is about the installation, not the contents it manages. For infrastructure tools it is likewise not an inventory of hosts, files or network configuration. Home Assistant integrations include the HA version for compatibility; only Tapo Local has an optional approved device-model aggregate.

The live [software page](https://telemetry.gigabytegrove.net/products) identifies registered products, permitted fields and actual server-side acceptance status. Server acceptance alone does not establish that a current client release reports or that any particular installation has consented. Check the documentation for your installed version.

## What to expect if reporting fails

The reporting contract requires independent background operation. A client should enforce timeouts, retry no more frequently than necessary, and leave normal functionality unaffected if the service cannot be reached. Local device control remains independent of the reporting endpoint.

## Further information

- [The retained dataset, privacy and deletion](privacy.md)
- [Product policies](products.md)
- [Developer API reference](protocol.md)
- [Administration and recovery](administration.md)
- [Architecture and rollout](roadmap.md)
