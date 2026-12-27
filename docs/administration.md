# Administrator operations

## First deployment and password changes

The normal deployment creates a random bootstrap password in the persistent data directory. Its file is owned by the container UID/GID (10001) with mode 0400. On dockeradm the path is:

```text
/root/builds/open-telemetry/data/admin-password
```

Retrieve the initial password locally, sign into /admin over HTTPS as admin, and select **Change administrator password**. Enter the current password, then confirm a new password 12–256 bytes long (use a long unique passphrase). The server persists a salted PBKDF2-SHA256 verifier with 600,000 rounds and updates the active credential immediately. The bootstrap plaintext is replaced; the new password cannot be recovered from that file. Failed updates leave the existing credential intact. The browser may prompt for the new credentials again.

The endpoint uses Basic authentication over HTTPS, requires the current password again and validates a CSRF token. Twelve failed authentication attempts in a minute temporarily throttle the administration route; the counter is in memory and does not persist source IPs. Do not expose the plain HTTP backend directly to the Internet.

## Recover a forgotten password

On dockeradm, enter a new password without exposing it in shell history. The reset command accepts standard input, writes the same verifier format, and does not modify the installation database. Restart the service to reload it.

```bash
bash <<'RESET_OPEN_TELEMETRY_PASSWORD'
set -Eeuo pipefail
read -r -s -p 'New administrator password: ' PW </dev/tty
printf '\n'
read -r -s -p 'Confirm password: ' CONFIRM </dev/tty
printf '\n'
[[ "$PW" == "$CONFIRM" ]] || { echo 'Passwords do not match.' >&2; exit 1; }
printf '%s\n' "$PW" | docker exec -i open-telemetry /open-telemetry reset-admin-password
unset PW CONFIRM
docker restart open-telemetry
RESET_OPEN_TELEMETRY_PASSWORD
```

Do not use this command on v0.1.0: reset support begins in v0.1.1. A rollback to v0.1.0 after changing the password requires a compatible plaintext bootstrap credential; never treat a stored verifier as a password. If such a rollback is necessary, reset a temporary legacy bootstrap credential locally and restore the newer version promptly.

## Product management

The administration page displays observed installation counts and active-version distribution. Products can be registered with a unique slug and prefix; new registrations start disabled. Enabling reporting changes API acceptance only and does not alter clients or establish consent. Disable acceptance if a client rollout must be paused. Disabling a product does not itself delete existing records.

## Storage and backup

Data is stored at /data in the container. The persistent volume/bind mount must retain the SQLite database and administrator credential file. Avoid moving or deleting the database during upgrades.

The binary supports an online SQLite backup command with a private writable destination. Backups contain reporting data and write-token verifiers. Retain them according to the operator's documented backup policy, secure the files, and reapply applicable deletions when restoring older backups. Restore only with the service stopped.

The deployment script backs up the existing database and retains the prior container for rollback. A prior stopped rollback container is preserved under a timestamped name on subsequent deployments.

## Deployment checks

- Check healthz locally and via HTTPS.
- Confirm public pages, product list and logo load.
- Authenticate at /admin and verify the reporting settings.
- Keep public statistics disabled unless intentionally enabled.
- Audit reverse proxy and infrastructure logs before accepting production reports.
- Verify backup permissions and retention.
