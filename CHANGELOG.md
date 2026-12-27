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
