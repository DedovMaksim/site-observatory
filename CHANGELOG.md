# Changelog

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
