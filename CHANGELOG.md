# Changelog

## 0.1.6 — Security hardening

- Server-side, single-use authentication challenges.
- Bounded challenge lifetime and verification attempts.
- Authentication challenge revocation.
- Strict JSON and canonical write-token validation.
- Cross-site mutation protection.
- Bounded API processing.
- Session-bound GitHub repository imports.
- Fixed GitHub API destination and redirect rejection.
- Ephemeral GitHub credentials.
- Database capacity limits and storage accounting.
- Persistent SQLite connection protections.
- Foreign key enforcement after connection replacement.
- Dependency remediation for GO-2026-5024.
- Pinned container builder.
- Restricted container runtime.
- Qualification-gated local deployment.
- Database-aware rollback.
- No additional telemetry collection.


## 0.1.5 — Administration workspace refinement

- Corrected administrator header, sidebar and content alignment.
- Improved dashboard density, navigation spacing and management forms.
- Refined responsive administration and sign-in layouts.
- Added request-driven skeleton loaders and form submission indicators.
- Added accessible request status announcements and reduced-motion support.
- Removed the authenticator field from the initial sign-in screen.
- Added a separate authenticator challenge after password verification
  when two-factor authentication is enabled.
- Preserved TOTP replay protection, recovery codes and session security.
- Preserved existing telemetry records, product settings and API compatibility.

## 0.1.4 — Administrator security and management

### Administrator authentication

- Replaced HTTP Basic Authentication with a native sign-in interface.
- Preserved existing administrator credentials and password management.
- Added revocable administrator sessions and session-specific CSRF protection.
- Added optional time-based two-factor authentication.
- Added ten single-use recovery codes and host-side authenticator recovery.
- Added administrator session revocation and automatic session expiration.

### Administration workspace

- Added dedicated administrator navigation, separate from the public portal.
- Added individual pages for the software registry, manual registration,
  GitHub repository discovery, installation statistics, device statistics,
  administrator security and password management.
- Preserved independent public visibility and report acceptance controls.
- Preserved GitHub PAT-based repository discovery and selective registration.
- Improved responsive layouts, keyboard focus and management organization.

### Compatibility and privacy

- Existing installation identifiers and telemetry API remain compatible.
- Existing telemetry records and product registry are preserved.
- Private software remains excluded from public listings and statistics.
- No additional telemetry fields or external authentication services.
- Existing single-container deployment architecture is retained.

### Qualification

- Automated authentication, session and CSRF tests.
- Authenticator verification and replay protection tests.
- Single-use recovery code tests.
- Authenticated and unauthenticated administration route tests.
- Go test, Go vet and container compilation qualification.

# Open Telemetry 0.1.3

- Separate administrator-controlled public visibility from reporting acceptance; filter public directory, homepage and statistics.
- Discover organization repositories with a request-only GitHub PAT; select and import hidden, disabled products or link existing registrations.
- Preserve existing database registrations and reporting settings through a one-time visibility migration.
- Remove static portfolio listings from public documentation; the live public directory reflects explicit settings.

# Open Telemetry 0.1.2

- Present the full registered product portfolio on the homepage and in documentation, with separate coverage of other public Gigabyte Grove projects.
- Explain the standard reporting policy using specific application and infrastructure examples; show both standard and Home Assistant API payloads.
- Preserve all existing product registrations, acceptance states, data and API behavior. No reporting-enabled clients are introduced.

# Open Telemetry 0.1.1

- Administrator-selected password through the authenticated dashboard, with current-password confirmation, CSRF protection, salted PBKDF2-SHA256 storage, persistent recovery CLI and authentication throttling.
- Expanded site content: reporting purpose, actual fields and limits, retention, report lifecycle, identifiers, consent, deletion, compatibility and operational boundaries.
- Reworked branded public layout, article navigation, accessible FAQ disclosures, structured data tables, coherent footer and responsive settings page.
- Expanded repository documentation with administrator recovery, full developer qualification checklist, and product-specific policies.
- Preserve earlier stopped rollback containers during subsequent upgrades; no data or product settings are reset.
- Reporting API v1 and its payload remain unchanged. No client software has been modified.

# Open Telemetry 0.1.0

- First standalone Go and embedded SQLite release.
- Official Gigabyte Grove logo, favicon and brand-aligned public interface.
- Installation ID lookup, full retained basic history, latest optional device snapshot and JSON export.
- Validated reporting API with separate client-generated write credentials, deduplication and authenticated deletion.
- Private administrator dashboard, product registration and per-product reporting control.
- Aggregate public statistics, disabled by default; no report collection is enabled by default.
- Configurable 30–365 day retention, daily-use version statistics, optional device totals and model quantities, and SQLite backup command.
- Self-contained, non-root multi-architecture Docker build. No client applications have been changed.

Before enabling a product, verify proxy/infrastructure log handling, consent and distribution requirements, and client behavior. Installation counts are not individual user counts.
