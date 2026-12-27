# Architecture and rollout

The service consists of a standalone Go HTTP application and embedded SQLite. A reverse proxy terminates HTTPS. The public portal, reporting API and administration query the same database. The application does not require a dedicated database or analytics sidecar.

Product registration is separate from client implementation. The reporting client generates a random ID and independent write credential, applies its documented policy, and sends the narrow payload asynchronously. The API accepts reports only for enabled products. Administrative credentials use a locally persisted salted verifier after the bootstrap password is replaced.

## Release process

Open Telemetry is built on dockeradm using temporary build containers in /root/builds/open-telemetry. Build and publish with deploy/release.sh, then deploy using deploy/install.sh. No GitHub Actions. The previous container and database backup are preserved; the production hostname and port stay unchanged.

## Rollout

1. Deploy and verify the public Transparency Center and administration.
2. Audit upstream logging, backup expiration and restore procedures.
3. Establish product-specific reporting policies, applicable consent and distribution requirements.
4. Notify existing users and qualify a client through the reporting protocol checklist.
5. Enable the relevant product and release the client through its normal release channel.
6. Verify records against the actual outgoing data and repeat per product.

Rollout is per product, across the registered software portfolio. A Home Assistant integration, a self-hosted application and an infrastructure tool use the same standard installation contract, with only explicitly approved extensions. Tapo Local is the proposed first client, not the exclusive purpose of the service. Subsequent implementations will be evaluated independently for Monita, Calden, RecipeCove, YayMo, Zero1NAS, Zero1Connect, SimpleSCP, NPM Improved, OS Central and the other registered Home Assistant integrations. This is a rollout direction, not a promise that those clients already report or a fixed release schedule.

## Future work

Potential improvements include historical aggregate snapshots, additional administrative backup/restore controls and reusable client libraries. These are not represented as current functionality. Public aggregate statistics are observations of participating installations rather than lifetime installations or distinct people.
