# Changelog

## v0.12.1 — Link inventory (foundation)

- Collect internal and external HTTP(S) links from HTML already fetched by the opt-in sitemap page audit. Resolve relative links against the final response URL and HTML base, normalize destinations, retain one representative anchor and deduplicate per source page. Same-host classification matches the existing sitemap policy.
- Store source/target relationships with a freshness and truncation marker in additive SQLite tables. Failed observations preserve the last inventory as stale; successful empty pages clear it. Removing sitemap sources or changing the monitored URL removes their inventory.
- Bound collection to 200 destinations and 32 KiB of URL/anchor text per page, 100,000 source-target edges per monitor. Long and unsupported references are not fetched. Only static HTML navigation links are covered.
- No new HTTP requests, schedule, interface, link-status checks, REST/MCP methods or notifications in this foundation patch. Existing page audit remains the opt-in control. Tests cover extraction, storage lifecycle and integration with the existing fetch.

## v0.11.3 — SpaceWeb missing account status

- Accept the observed live SpaceWeb billing shape: numeric balances, an empty `blockInfo` array and an empty account status. Show unknown account status explicitly; do not infer active/blocked status or an expiry date. Keep manual reminders and known-date alerts unchanged.
- Regression fixtures cover the observed shape and persistence with missing status. No schema migration.


## v0.11.2 — Hosting API reliability

- Accept SpaceWeb billing objects and single-item envelopes, and retain valid balances when a blocking forecast is unavailable or ambiguous. Unknown deadlines never produce zero-day expiry alerts; manual dates remain independent.
- Show API errors inside the affected hosting profile, with allowlisted diagnostic categories for SpaceWeb and Timeweb; never expose raw provider errors or secrets.
- Open and prefill the local shared-service form after API connection for profiles without services (Beget, SpaceWeb, Timeweb). Creation still requires explicit confirmation.
- Keep Timeweb's existing API address, confirmed by provider support. No change to Telegram transport or existing bindings. Regression tests cover unknown vs real zero-day forecasts; live VDS verification remains required.


## v0.11.1 — Notification Preferences

### Added
- Nine independent Telegram notification categories grouped on the Settings page.
- Persisted SQLite preferences, atomic form saves, and category-aware notification enqueueing and delivery.
- A paused category retains its existing messages and retry schedule without blocking enabled categories.
- Legacy outbox classification for recognized message prefixes, with conservative handling of ambiguous messages.

### Compatibility and verification
- Additive migration preserves existing credentials, master and DOWN/UP settings, and queued messages. New category switches default to enabled.
- Turning off notifications does not stop monitoring, incident tracking or SEO checks. Manual test messages remain available with a configured transport.
- Regression tests cover independent switches, SQLite migration and rollback, queue preservation and restart, direct/Relay delivery with local HTTP test servers, and form validation.
- No changes to the notification transport configuration, REST/MCP interfaces or crawl limits. Existing transport eligibility rules remain unchanged. Live VDS verification and actual Telegram delivery remain to be tested.

## v0.11.0 — SEO Indexability

### Added
- Canonical diagnostics for HTML and HTTP Link declarations, normalized comparison, target observations and conflicting signals.
- Meta robots and X-Robots-Tag diagnostics, separate Googlebot and Yandex decisions, and saved robots.txt rule matching with origin and freshness checks.
- Redirect traces, loops, malformed locations, limits and mixed redirect types.
- Conflict findings and severity, seven potential indexability statuses, and overlapping incomplete diagnostics.
- Site-wide summaries, expandable page diagnostics, combined filters and pagination.
- Three read-only REST endpoints and three MCP tools; local SQLite and remote HTTPS MCP modes.

### Changed
- Neutral SEO overview styling, Russian explanations, and clearer distinctions between unchecked and unknown data.
- Build page detail views only for visible results; fetch full filtered SQL rows after pagination.
- Read page observations and robots.txt in one SQLite snapshot.
- Reject ambiguous Authorization headers.

### Compatibility and verification
- Additive SQLite migrations; existing audit history is retained. Old diagnostics remain unknown until refreshed.
- Existing REST and MCP tools remain available. No change to the global page crawl budget or individual Telegram notification policy.
- Tests cover migration from v0.10.2 SEO schemas, concurrent storage reads, API authorization, UI/API/MCP parity and recrawl recovery. Benchmarks cover 1,000 and 5,000 sitemap URLs.
- Production browser, VDS and remote client smoke tests are required after deployment.

## v0.10.2 — UI Polish

Previous baseline: compact SEO overview, responsive cards, accessible help controls and light/dark themes. Earlier version notes remain in [README.md](README.md).
