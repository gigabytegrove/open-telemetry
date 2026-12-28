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

The administration page displays observed installation counts and active-version distribution for every registered product. Public statistics include only explicitly listed products.

- **Public directory:** List or hide a product independently of reporting. Hiding excludes it from public software listings and aggregate statistics. Existing records and authenticated installation-ID lookup remain intact.
- **Report acceptance:** Enable or disable the API for a product. This does not change clients or establish consent, and disabling does not delete data.
- **Repository link:** Enter or clear a Gigabyte Grove GitHub repository URL or owner/name in the private admin dashboard.
- **Manual registration:** Register with a unique slug and prefix, optional repository and HA compatibility flag. New registrations are hidden and disabled.

### Discover and select GitHub repositories

Create a fine-grained GitHub personal access token with Gigabyte Grove as resource owner, the intended repository access, and read-only Metadata permission. Organization approval or SSO authorization may be needed depending on the organization settings. Open /admin/repositories, enter the token and select Discover repositories.

The server sends the token only to GitHub's fixed HTTPS API endpoint to list repositories available to that token, including private repositories. It neither stores the token nor sends it back to the browser. The discovered inventory is held in memory for up to 15 minutes for the import selection; it is not published. The import page displays GitHub visibility for context, not as authorization to list publicly.

Select the repositories that apply to Open Telemetry, review name, slug, prefix and HA status, and import. Existing linked products are skipped; to link an unlinked existing product use its current slug and prefix. New products are hidden and reporting disabled. Imports are transactional and reject conflicting links and identifiers without partially registering the batch. Return to Administration to change public visibility and reporting independently.

During the first catalog upgrade, existing database registrations and report-acceptance settings are retained. Only the small built-in published catalog is listed initially; other existing rows become hidden. Subsequent restarts preserve the administrator's visibility choices.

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

## Native administrator security

Administration uses a native sign-in form at `/admin/login`.
The existing administrator username remains `admin`.

Optional time-based two-factor authentication is configured at
`/admin/security`. Authenticator setup uses a 160-bit random key,
six-digit codes and a 30-second period. Recovery codes are single-use
and stored as SHA-256 hashes.

Enabling or disabling two-factor authentication revokes all existing
administrator sessions. Changing the administrator password also
revokes existing sessions.

Use HTTPS for administrator access. Secure cookies are enabled by
default. Do not disable secure cookies on an Internet-facing service.

Authenticator secrets are stored in the protected application database.
Protect database backups with the same access controls as live data.

If both the authenticator and recovery codes are lost, a trusted host
operator can reset two-factor authentication using:

    docker exec open-telemetry /open-telemetry reset-admin-totp
    docker restart open-telemetry

This operation does not reset the administrator password or remove
telemetry records.

## Administration workspace

The administrator interface has its own navigation, independent of
the public transparency portal.

| Route | Purpose |
| --- | --- |
| `/admin` | Reporting overview |
| `/admin/products` | Product registry and reporting controls |
| `/admin/products/register` | Manual product registration |
| `/admin/repositories` | GitHub repository discovery and selection |
| `/admin/statistics` | Installation and version statistics |
| `/admin/devices` | Optional device statistics |
| `/admin/security` | Two-factor authentication and session management |
| `/admin/password` | Administrator password management |

All management routes require an authenticated administrator session.
Public visibility and report acceptance remain independent controls.


### Two-stage administrator sign-in

Enter the administrator username and password on the initial sign-in
screen. If two-factor authentication is disabled, a successful password
verification establishes the administrator session immediately.

If two-factor authentication is enabled, successful password verification
opens a separate authenticator challenge. Enter a current authenticator
code or an unused recovery code to complete sign-in.

The challenge expires after five minutes. Passwords are not retained
between authentication stages.

Administration navigation displays loading feedback during pending
requests. Forms display submission feedback to discourage duplicate
submissions.
