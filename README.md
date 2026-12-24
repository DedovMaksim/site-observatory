# Site Observatory

**Self-hosted website monitoring, technical diagnostics and SEO change detection — built with Go and SQLite.**

Site Observatory is a lightweight web application for monitoring the availability and technical health of websites. It combines uptime checks, incident history, TLS/DNS/domain diagnostics, sitemap and robots.txt monitoring, and an optional page-level SEO audit. A read-only REST API and a local or HTTPS-backed MCP server let external tools and AI assistants analyze the same monitoring data.

**Status:** v0.11.3 **Beta** · Go 1.27 · SQLite · server-rendered web UI · light/dark theme · single administrator

**Author:** [Maksim Dedov](https://maksimdedov.ru/) · [GitHub](https://github.com/DedovMaksim)

> **Beta software:** Tested locally on Windows and by automated Go CI, including Linux cross-builds. Production deployment, restore procedures and internet-facing hardening must be validated for your environment. Do not treat monitoring alerts as the only source of operational or domain-renewal reminders.

## Features

| Area | What it does |
| --- | --- |
| **Uptime & incidents** | Checks HTTP/HTTPS endpoints on a schedule, records response codes and latency, calculates 24-hour availability, tracks DOWN/UP incidents and shows charts |
| **Notifications** | Sends Telegram test messages and nine independently configurable categories of automated notifications via a durable queue |
| **TLS & DNS** | Tracks certificate verification and expiration, DNS A/AAAA addresses and detected changes |
| **Domain expiry** | Uses RDAP where available; falls back to TCI WHOIS `paid-till` for .ru/.рф; allows manual expiry overrides and renewal reminders |
| **Sitemap.xml** | Supports sitemap indexes, nested XML and gzip; detects added/removed URLs and maintains change history |
| **Robots.txt** | Watches availability and content changes; highlights potential root-disallow rules and sitemap-directive changes |
| **Page SEO audit** | Optionally checks URLs from sitemap for HTTP status, HTML title, canonical, robots, meta description and H1–H6, with filtered reports, manual recrawls and potential indexability diagnostics |
| **Hosting monitoring** | Dedicated hosting accounts and services dashboard, independent manual expiry tracking, encrypted Beget, SpaceWeb and experimental REG.RU, Timeweb and FirstVDS integrations, site matching and Telegram reminders |
| **REST API** | Read-only JSON endpoints authenticated with separate Bearer API keys |
| **MCP** | Stdio server exposing ten read-only tools for AI agents, using local SQLite or a remote HTTPS REST API |

### How monitoring behaves

- **HTTP health:** HTTP 200–399 is considered healthy; three consecutive failures mark a monitor DOWN and two consecutive successes after an incident mark it UP.
- **Diagnostics:** TLS, DNS and basic SEO checks run independently of availability monitoring.
- **Domains:** Registration dates are checked approximately daily; renewal notifications use thresholds of 30, 14, 7 and 1 day when Telegram is configured.
- **Sitemap and robots.txt:** Opt-in monitoring, approximately daily, with bounded retrieval and change tracking.
- **SEO pages:** Opt-in only; up to **five pages per minute** across all monitored sites, at least **two seconds** between requests, and a normal revisit interval of **24 hours** (manual requests and alert confirmation can bypass this interval). Metadata changes are logged. New HTTP errors, `noindex` and missing titles require a subsequent confirmation check before Telegram alerting. Ordinary title/canonical edits do not trigger Telegram.

This is static HTTP/HTML analysis, **not a browser-based crawler**. It does not execute JavaScript or guarantee how search engines will index a page. An intentional `noindex` or different canonical is not automatically a site fault.

## SEO Core (v0.10.0)

The Pages detail view includes description and first H1 text, Unicode description length, tag counts, empty headings and heading-level skips. Multiple H1 tags and skipped levels are diagnostic suggestions, not definitive ranking errors. The HTML5 parser does not execute JavaScript or evaluate CSS visibility. Extended data is available only for successfully retrieved, nonempty HTML; previous rows become eligible as they are revisited. A separate additive SQLite table stores the latest extended snapshot, not full HTML or historical extended values.

Use **Переобойти сайт** to enqueue current sitemap URLs, or **Перепроверить URL** for an individual checked page. The queue is durable, deduplicated and shares the existing global worker budget; alert confirmations precede individual requests, then site-wide requests, then scheduled checks. Paused audits do not run. Removed sitemap URLs are skipped. The latest batch progress is retained across restarts; completed means a saved result, including HTTP failures. Progress updates automatically in the visible detail page; refresh the page to update the results table and issue counts. Large manual batches may delay ordinary checks. A repeated full-site request during a full-site batch does not restart it. REST and MCP remain read-only.

Description and heading findings do not generate individual Telegram messages. The daily report includes compact aggregate counts for enabled audits with a sitemap baseline; categories may overlap and represent latest stored results, not changes within 24 hours.

Before updating an existing installation, back up the entire persistent data directory with the service stopped and verify available disk space. The new tables are created automatically. CI covers synthetic HTML, migration, queue persistence, web authentication/CSRF, REST and MCP integration. Live-site and browser smoke tests remain necessary after deployment.

## SEO Core Polish (v0.10.1)

- SEO findings are grouped into availability errors, items requiring review and recommendations. These categories are review priorities, not guaranteed ranking effects.
- Metric explanations and clickable counts link to existing filters; selecting a count resets search and pagination to show site-wide findings.
- Basic crawl coverage and extended HTML data coverage are shown separately, including checked URLs without extended data and URLs not yet checked. Extended coverage need not reach 100%.
- The authenticated web detail page polls progress every 30 seconds while visible, with a 10-second request timeout and no overlapping requests. The result table and issue counters remain unchanged until a manual refresh.
- Responsive controls, keyboard-accessible links and horizontally scrollable tables improve the audit interface on narrow screens.

No database schema migration, crawler policy, notification policy or public REST/MCP contract change is introduced by this patch. The internal session-authenticated progress endpoint is read-only. Verify progress polling, mobile layouts and both themes in a browser after deployment.

## UI Polish (v0.10.2)

The SEO overview uses side-by-side crawl and extended coverage indicators on wide screens, compact severity cards and full-card filter links. Help controls remain independently keyboard accessible. Zero counts are neutral before relevant audit data exists and green when data is available. The responsive layout retains the existing light and dark themes. Progress polling, crawler behavior, database schema and public API contracts are unchanged.

## SEO Indexability (v0.11.0)

The page audit now diagnoses HTML and HTTP Link canonical declarations, meta robots and X-Robots-Tag directives, saved robots.txt crawl rules, redirect chains and conflicting signals. Googlebot and Yandex have separate potential indexability summaries. Each sitemap URL belongs to one of seven technical status buckets per crawler; incomplete diagnostics are an additional overlapping count.

The summary includes all current sitemap URLs, including unchecked URLs. The results table contains checked URLs only. Search, basic SEO filters, crawler, potential status and conflict severity can be combined before pagination. Summary counts refresh on page load; the existing progress polling remains separate.

This is an assessment of stored HTTP observations, not a search engine index report. Unknown data is not evidence that a page is healthy. Old results remain available after the additive database upgrade; missing diagnostics and robots.txt provenance become available through subsequent successful checks. No extra HTTP requests are made to calculate stored diagnostics, and no new individual Telegram alerts are introduced.

See [CHANGELOG.md](CHANGELOG.md) for the release summary. Before updating, back up the complete persistent directory and matching keys. The existing update script verifies the binary checksum, takes an offline backup and checks service health; it does not automatically roll back the database.

## Quick start — Windows / Git Bash

**Requirements:** Go 1.27 or newer, Git, a modern browser.

```bash
git clone https://github.com/DedovMaksim/site-observatory.git
cd site-observatory
cp .env.example .env
```

Edit `.env`: set `ADMIN_PASSWORD` to a unique, long password (at least 12 characters). For local development, keep `APP_ADDR=127.0.0.1:8080` and `COOKIE_SECURE=false`.

```bash
go mod download
go test ./...
go run ./cmd/server
```

Open **http://127.0.0.1:8080** and sign in as `admin`. On first startup Site Observatory creates `data/observatory.db`, session-signing material and other local state. After the admin account is initialized, remove `ADMIN_PASSWORD` from `.env`; the password hash remains in SQLite.

**Keep** `.env`, `data/`, `telegram.key`, API keys and backups out of source control. An existing `data/` directory contains your monitoring history and should never be overwritten during a code update.

## REST API v1 (read-only)

The REST interface shares application services with the web UI and MCP, but uses **API Bearer keys**, not browser login cookies. There are no API write routes.

To create a key, stop the running service and use the existing data directory:

```bash
go run ./cmd/apikey -data ./data -name local-client
```

The full credential is displayed **once**; store it securely. SQLite holds its SHA-256 hash, not the plaintext key. To revoke it, stop the service and run:

```bash
go run ./cmd/apikey -data ./data -name local-client -revoke
```

With the service running, test in Git Bash without adding a secret to shell history:

```bash
read -rsp "API key: " SO_API_KEY; echo
curl -fsS -H "Authorization: Bearer ${SO_API_KEY}" \
  http://127.0.0.1:8080/api/v1/summary
unset SO_API_KEY
```

| Method | Endpoint | Response |
| --- | --- | --- |
| GET | `/api/v1/summary` | Overall availability and open incident count |
| GET | `/api/v1/monitors` | Monitored sites and their most recent checks |
| GET | `/api/v1/monitors/{id}` | Detailed status: uptime, diagnostics, domain, sitemap, robots and page audit |
| GET | `/api/v1/incidents?monitor_id=1&limit=25` | Incident history (optional monitor filter) |
| GET | `/api/v1/domains` | Registration/renewal information |
| GET | `/api/v1/monitors/{id}/seo-issues?limit=25` | Current page-level HTTP/SEO findings |
| GET | `/api/v1/monitors/{id}/indexability` | Potential indexability counts by crawler |
| GET | `/api/v1/monitors/{id}/seo-page?url=...` | Stored diagnostics for one exact current sitemap URL |
| GET | `/api/v1/monitors/{id}/seo-conflicts?limit=25` | Paginated conflict findings and severity summary |

### Pagination and SEO filters

All five REST list endpoints accept `limit` (1–1000) and `offset` (0–10000000). SEO findings default to 100 records; incidents default to 25. Monitor and domain lists retain their full-list legacy response when neither pagination parameter is supplied. With explicit pagination their default page size is 100.

The original array keys (`issues`, `incidents`, `monitors`, `domains`) are preserved. Paginated responses also contain `total`, `limit`, `offset`, `returned`, `has_more`, and `next_offset` (null on the final page). Repeat the same filters and follow `next_offset` until `has_more` is false. SEO results are ordered by URL, incidents by start time and ID descending. Pagination reflects live data, not a frozen multi-request snapshot; changes between requests may affect membership.

SEO filters are combined with AND and applied before SQL LIMIT/OFFSET:

| Parameter | Values |
| --- | --- |
| canonical | missing, present, mismatch |
| title | missing, present |
| http_status | 100–599 or 0 for network failure |
| noindex | true, false |
| description | missing, present, multiple |
| h1 | missing, present, multiple |
| extended_issue | empty-headings, heading-skips, unknown, all |

Without SEO filters the endpoint returns legacy findings plus new extended SEO findings. With filters it returns matching checked URLs still in the sitemap. Title/canonical filters require a successful 2xx response without a recorded request error; older stored results do not distinguish HTML from other successful content types. Extended filters exclude unknown metadata except `extended_issue=unknown` or `all`. `extended_issue=all` returns all checked sitemap URLs, including healthy pages. The `extended` object contains description, description_count, description_length, h1, heading_counts (H1 through H6), empty_headings and heading_level_skips; null means unavailable. Monitor detail includes extended counts and `page_audit.manual_recrawl` progress.

Examples (replace monitor ID and use the Bearer key as shown above):

```bash
curl -fsS -H "Authorization: Bearer ${SO_API_KEY}" \
  'https://check.real-site.ru/api/v1/monitors/1/seo-issues?canonical=missing&limit=1000&offset=0'
curl -fsS -H "Authorization: Bearer ${SO_API_KEY}" \
  'https://check.real-site.ru/api/v1/monitors/1/seo-issues?canonical=missing&title=missing&limit=100'
```

Never place a Bearer token in a URL. Network-facing use requires HTTPS and appropriate access controls and rate limiting. The existing MCP tools and embedded recent checks/incidents remain available.

### Potential indexability and conflicts (v0.11.0)

All three new endpoints are read-only and use stored observations, without fetching the requested URL.

- `indexability`: returns monitor_id, evaluated_at, total, checked, unchecked and counts for all, googlebot and yandex. Each crawler has seven mutually exclusive buckets: indexable, noindex, crawl_blocked, noncanonical, redirect, unavailable and unknown. Incomplete overlaps those buckets. The summary includes unchecked sitemap URLs.
- `seo-page`: requires one exact, percent-encoded current sitemap URL (absolute HTTP(S), at most 2048 bytes, without credentials or fragments). Returns checked, checked_at, response URL/status, canonical, robots, crawl access, redirects, potential decisions and conflicts. Missing diagnostic snapshots may be null; an unchecked current member still returns HTTP 200. URLs outside the current sitemap return 404. This endpoint is not a live fetch or a URL normalization lookup.
- `seo-conflicts`: accepts limit (1–1000, default 100), offset (0–10000000), severity (critical, warning, info, unknown), scope (page, all, googlebot, yandex) and code (up to 128 lowercase ASCII letters, digits or underscores). Filters combine with AND; scope matches exactly, unlike the UI crawler filter which can include general/page findings. Summary counts cover matching findings before pagination; sitemap_pages and incomplete_pages cover the full sitemap. Sorting is by severity priority, URL, code, scope and related URL. An unknown but valid code returns an empty result.

Examples (run in Git Bash; replace monitor ID and URL):

```bash
read -rsp "API key: " SO_API_KEY; echo
BASE=https://check.real-site.ru/api/v1/monitors/1
curl -fsS -H "Authorization: Bearer ${SO_API_KEY}" "$BASE/indexability"
curl -fsS -G -H "Authorization: Bearer ${SO_API_KEY}" \
  --data-urlencode 'url=https://example.com/a?q=1&x=2' "$BASE/seo-page"
curl -fsS -G -H "Authorization: Bearer ${SO_API_KEY}" \
  --data 'severity=critical' --data 'scope=googlebot' \
  --data 'limit=25' --data 'offset=0' "$BASE/seo-conflicts"
unset SO_API_KEY BASE
```

Invalid input returns HTTP 400, invalid or missing Bearer authentication returns 401, and missing monitors or pages return 404. Error responses use a JSON error code. Do not interpret potential eligibility as actual search index inclusion.

## MCP server (stdio, local or HTTPS-backed)

Site Observatory provides a separate **read-only MCP server** for locally trusted AI tools. It does not expose a remote MCP port.

Download the matching `site-observatory-mcp-<os>-<arch>` artifact from a successful GitHub Actions run (Windows AMD64, Linux AMD64 or Linux ARM64). Each archive contains the executable and SHA256SUMS. Verify the checksum after extraction with `sha256sum -c SHA256SUMS` in Git Bash or Linux. On Windows, rename the verified executable to `site-observatory-mcp.exe` if using the example configuration below; on Linux, set executable permissions with chmod +x after extraction. CI cross-builds do not replace runtime smoke tests.

Alternatively, build a Windows executable from the repository root:

```bash
mkdir -p bin
go build -o bin/site-observatory-mcp.exe ./cmd/mcp
```

A VS Code workspace can use the following configuration in `.vscode/mcp.json` (**replace the paths with your own**):

```json
{
  "servers": {
    "site-observatory": {
      "type": "stdio",
      "command": "H:/Go/site-observatory/bin/site-observatory-mcp.exe",
      "args": ["-data", "H:/Go/site-observatory/data"]
    }
  }
}
```

In VS Code, start the server from the controls above the MCP configuration and enable its tools in your AI client. The example paths are local and must not be used for another machine without editing them. In local mode the executable opens the existing SQLite database using normal application startup (including migrations); it needs appropriate filesystem permissions. Its exposed tools are read-only, but the database connection itself is not opened in SQLite read-only mode.

Available tools:

| MCP tool | Purpose |
| --- | --- |
| `get_summary` | Overall monitor health |
| `list_monitors` | Monitors and current status |
| `get_monitor_status` | Detailed diagnostics for a selected monitor |
| `list_incidents` | Recent incidents |
| `get_seo_issues` | Sitemap page SEO/HTTP findings |
| `get_seo_pages` | Paginated SEO findings and extended metadata; accepts monitor_id, limit (1–100), offset, description, h1 and extended_issue |
| `get_domain_expiry` | Domain expiry information |
| `get_indexability_summary` | Potential indexability summary; monitor_id required |
| `get_seo_page_diagnostics` | Exact current sitemap URL diagnostics; monitor_id and url required |
| `get_seo_conflicts` | Paginated conflicts; monitor_id required, optional limit (1–100), offset, severity, scope and code |

MCP uses the `2025-11-25` protocol lifecycle over stdio and supports `tools/list` and `tools/call`. AI tools have **no monitor, user or settings mutation capabilities** through this server. A local MCP client still has access to the underlying operating-system account's files; configure it only in trusted workspaces.

### Remote HTTPS mode

The same stdio executable can run on a workstation without access to the VDS database. It calls the server's authenticated REST API; no remote MCP listener is needed. Use a dedicated API key and a trusted HTTPS origin. The client verifies TLS, refuses redirects, has a 30-second HTTP timeout and caps successful response bodies at 32 MiB.

Start it from Git Bash with credentials inherited through the environment:

```bash
export SO_API_URL=https://check.real-site.ru
read -rsp "API key: " SO_API_KEY; echo
export SO_API_KEY
./bin/site-observatory-mcp.exe
unset SO_API_KEY SO_API_URL
```

For an MCP client such as Orca, configure the executable as a stdio server with no local data argument, and supply SO_API_URL and SO_API_KEY using its environment/secret configuration. Exact client UI and configuration syntax may vary. Alternatively pass `-api https://check.real-site.ru` instead of SO_API_URL; the key must still be supplied through SO_API_KEY. Do not put keys in command-line arguments, committed configuration or chat logs. Restart the MCP process after replacing its executable. The three new tools require server v0.11.0 or later; earlier tools remain available on compatible older servers.

Example tool arguments:

```json
{"monitor_id":1}
```

for get_indexability_summary;

```json
{"monitor_id":1,"url":"https://example.com/a?q=1&x=2"}
```

for get_seo_page_diagnostics;

```json
{"monitor_id":1,"severity":"critical","scope":"googlebot","limit":25,"offset":0}
```

for get_seo_conflicts. Follow next_offset while has_more is true. All tools are read-only; remote access uses the permissions of the supplied API key. Verify tools/list and all ten tools after upgrading both client and server.

## Deploying to Linux VDS

The preferred production topology is **HTTPS → Nginx reverse proxy → Go service on 127.0.0.1:8080 → private SQLite directory**.

1. Create an unprivileged OS account and application directory; never run the application as root.
2. Build a Linux binary using Go or download a matching CI build artifact, and put it in `/opt/site-observatory`.
3. Create a private persistent directory such as `/var/lib/site-observatory`, owned by the service account. Configure `DATA_DIR` accordingly.
4. Use `deploy/site-observatory.service` as a starting point for systemd and provide a protected `/etc/site-observatory.env`.
5. Configure the HTTPS virtual host in ISPmanager/Nginx, forwarding traffic internally to the Go listener. The file `deploy/nginx.conf.example` is **an example**, not an instruction to overwrite an existing ISPmanager configuration.
6. Set `APP_PUBLIC_URL` to the actual HTTPS origin and `COOKIE_SECURE=true`. Restrict who can reach the admin panel and API.
7. Configure monitoring, Telegram and backups; test restoration before relying on the server.

**Do not expose port 8080 publicly.** On a VDS already hosting other websites, coordinate web-server changes with the existing administrator and avoid replacing global Nginx or Apache settings.

### Backup and recovery

SQLite uses WAL mode, so copying a live `.db` file on its own can produce an incomplete backup. Use the repository's `scripts/backup.sh` for a consistent SQLite snapshot, or stop the service and back up the entire data directory. Keep `telegram.key`, `session.key` and `hosting.key` with the database as applicable; protect off-host backups. Losing `telegram.key` prevents decryption of previously saved Telegram bot tokens.

```bash
DB_PATH=/var/lib/site-observatory/observatory.db \
BACKUP_DIR=/secure/backups \
bash scripts/backup.sh
```

The included `compose.yaml` offers an alternative container workflow. Review environment variables, persistent volume mounts and HTTPS proxy configuration before deployment.

## Configuration

| Variable | Meaning |
| --- | --- |
| `APP_ADDR` | HTTP listener, default `127.0.0.1:8080` |
| `DATA_DIR` | Persistent database and key files, default `./data` |
| `ADMIN_PASSWORD` | Initial admin bootstrap password; remove after first successful startup |
| `APP_PUBLIC_URL` | Public origin, use HTTPS behind the proxy |
| `COOKIE_SECURE` | Set to `true` when using HTTPS |
| `ALLOW_PRIVATE_TARGETS` | Default `false`; do not enable for untrusted or internet-facing installations |

Site Observatory enforces URL validation and public-IP restrictions for outgoing checks. As a single-admin **Beta**, it has not been independently security audited. Treat SSRF controls, account access, reverse-proxy rate limits and credential storage as production-critical.

## Repository layout

```text
cmd/
  server/              Web UI and background workers
  apikey/              Local API key provisioning
  mcp/                 MCP stdio executable (local or HTTPS-backed)
internal/
  api/                 REST v1 handlers
  auth/                Login, sessions and CSRF
  config/              Environment settings
  monitor/             HTTP checking
  observatory/         Shared read-only service for REST and MCP
  storage/             SQLite schema, state, alert histories
  web/                 Templates, CSS and web handlers
  ...                  Diagnostics, domain/sitemap/robots/SEO workers
deploy/                Example systemd, Nginx and Docker resources
scripts/               Maintenance and backup tools
.github/workflows/     CI, tests and cross-platform builds
```

## Development and project status

```bash
go vet ./...
go test -race ./...
go build ./cmd/server
go build ./cmd/mcp
```

GitHub Actions runs static checks, race-enabled tests and cross-builds for Windows AMD64, Linux AMD64 and Linux ARM64. **Passing CI does not replace production smoke tests.**

The project is currently an evolving **v0.11.1 Beta**. Future work may include hardened VDS deployment, backup/restore validation, richer audit reporting and additional monitoring integrations.

## Author and licensing

Developed by **[Maksim Dedov](https://maksimdedov.ru/)**. Source repository: [DedovMaksim/site-observatory](https://github.com/DedovMaksim/site-observatory).

**License:** not selected. The repository is public; no open-source licensing rights should be assumed. A LICENSE file and public release policy can be added separately if the project is published.


## Notification preferences (v0.11.1)

Open **Settings → Telegram notifications** and save the desired categories:

| Group | Independent switches |
| --- | --- |
| Availability | Confirmed outage (including possible mass outages), recovery, critical slowdown and speed recovery |
| Domains and hosting | Domain registration expiry, hosting payment expiry |
| Technical SEO | Sitemap errors and significant changes, robots.txt errors and critical changes, confirmed page SEO issues and recovery |
| Reports | Daily report |

The master switch pauses all automated notification delivery without changing individual selections. Settings are persisted in SQLite and take effect without restarting the service. Muting notifications does not stop monitoring, incident tracking or SEO history. A manual test message remains available even when automated notifications are off, provided the transport is configured.

New events in a disabled category do not enqueue messages. Already queued messages in that category are held without changing their retry counters or due dates; other categories can continue. Re-enabling a category resumes eligible queued messages, including older ones. A network request that was already started may still finish after a switch change.

On upgrade from v0.11.0, the existing master and outage/recovery switches, encrypted credentials and queued messages are preserved. All seven new category switches default to on. The additive SQLite migration assigns categories to recognizable historical message prefixes; ambiguous older messages (including report continuations that could belong to hosting or the daily report) remain in the queue until all categories are enabled. Nothing is automatically deleted by muting a category. Once queued, alerts are not revalidated against live site conditions before delivery.

Delivery configuration and eligibility rules for existing producers are unchanged. In particular, some legacy domain, sitemap, robots and SEO page alert producers still require stored direct credentials even when Relay is active; changing preferences does not remove that requirement or fix external network connectivity. The daily report scheduler also respects the server-side `DAILY_REPORT_ENABLED` setting.

## Telegram HTTPS Relay (optional)

When a hosting provider cannot reach `api.telegram.org:443`, Site Observatory can send notifications through an existing, trusted HTTPS Relay. The default remains direct Telegram Bot API delivery.

Configure these two environment variables together (for a systemd deployment, put them in `/etc/site-observatory.env` with restricted permissions):

```dotenv
RELAY_URL=https://site-pinger-telegram.dedovmaxim.workers.dev
RELAY_SECRET=REPLACE_WITH_YOUR_PRIVATE_RELAY_SECRET
```

This Relay uses an authenticated `POST` request with `Authorization: Bearer <RELAY_SECRET>`, `Content-Type: application/json`, and the body `{ "text": "notification" }`. The Worker already stores its own Telegram Bot Token and Chat ID: Site Observatory does **not** send its local Bot Token or Chat ID to the Worker. The recipient is therefore configured **on the Worker side**. Relay mode is active only when both environment variables are set; a missing variable prevents service startup rather than silently falling back to direct delivery. Incoming error messages and logs do not include the secret, and HTTP redirects are not followed for Relay requests.

After updating the environment and restarting `site-observatory.service`, open the web **Settings** page and send a test message. Existing Telegram notification settings (master switch and per-category preferences), the durable outbox, retries and other site monitoring functions remain unchanged. **Never commit or share `RELAY_SECRET`**. Use a long unique secret and rotate it if exposed.

## Updating a standard Linux systemd deployment

For a trusted, locally downloaded CI binary, use `sudo bash scripts/update.sh /path/to/binary EXPECTED_BINARY_SHA256 http://127.0.0.1:8080/login` (replace the port with your configured APP_ADDR). Obtain the expected SHA-256 of the **binary**, not the ZIP, from a trusted source. The script assumes the standard /opt and /var/lib layout and requires root, Python 3, curl, flock and systemd. It checks the existing configuration, takes an offline backup of the data and keys, replaces the executable and checks the local login endpoint. On failure it attempts to restart the previous binary; it does not automatically restore the database because future schema changes may require manual recovery. Never use it for an incompatible schema migration without a tested restore plan. Test on a non-production instance first. No web-server configuration is changed.

In Relay mode the Settings page hides direct Bot Token and Chat ID fields, preserving saved credentials for a later switch back. Delivery mode is configured only through server environment variables.

## Daily Telegram report

Enabled by default at 09:00 in `APP_TIMEZONE` (default `Europe/Moscow`). Set `DAILY_REPORT_ENABLED=false` to disable or `DAILY_REPORT_TIME=HH:MM` to change the schedule. The report uses stored data only, includes domains expiring within 30 days (including overdue and unknown dates), SSL expiry, monitoring statistics and hosting deadlines with separate provider summaries. If the service starts after the scheduled time, today's report is queued once; previous days are not backfilled. The durable queue retries failed delivery. As with other Telegram messages, a network failure after remote acceptance can cause a duplicate delivery. Long reports are split into multiple messages. Reports are independent of DOWN/UP notification switches but respect the main Telegram enabled setting and the Daily report category. A report that was not queued while disabled may be queued when re-enabled later on the same day. The environment variable controls report generation; to pause delivery of already queued report messages, disable the Daily report category in Settings.

## Advanced monitoring (v0.9.3)

- DNS, TCP and TLS timing is aggregated across connection attempts and redirects. TTFB is elapsed time from the beginning of the check to the first byte of the final response; total latency ends at response headers or error. These are not full page-load measurements. Missing measurements are displayed as unavailable.
- The checker alternates resolved IPv4 and IPv6 addresses, with bounded sequential TCP attempts. It does not retry HTTP or TLS failures on another address and does not bypass public-IP validation.
- Each monitor has a slow-response threshold (default 2000 ms; 0 disables). Three consecutive successful checks above the threshold set the ordinary UI slow indicator; two at or below it clear that indicator. Since v0.9.8, immediate Telegram alerts require three consecutive successful checks at or above three times the configured threshold. Two consecutive successful checks at or below the ordinary threshold clear a critical episode and queue recovery; a DOWN transition or configuration edit resets the critical state without a speed recovery message. Slow successful checks remain successful for uptime. Alerts respect the global Telegram switch.
- One or two consecutive failed checks followed by a successful check on an UP monitor are recorded as transient failures. Possible mass failures are correlated when at least three registered domains have recent network errors within five minutes. This heuristic does not establish a common cause or suppress individual outage alerts.
- The successful-check ratio is retained. Estimated time availability uses the previous check's result between adjacent observations of the same configuration, with gaps exceeding twice the configured interval plus five seconds excluded. No extrapolation after the last check; legacy records lack the required interval metadata. Coverage describes the fraction of the requested window for which an estimate is available. The daily report aggregates observed seconds across enabled monitors.
- Upgrading from v0.9.1/v0.9.2 creates additive SQLite tables automatically. Preserve the existing database, keys and environment. The first daily report may be queued immediately after startup if today's scheduled time has passed. Test on a database copy and keep a verified offline backup before deployment.
- CI artifacts now include a SHA-256 checksum for the actual executable. Use that checksum (not the ZIP digest) with the update script.

## Hosting monitoring (v0.9.8 Beta)

Open the dedicated Hosting (Хостинги) page at `/hosting`. Create an account and its services independently of website monitors. Search accounts, services or linked sites, filter by provider or status, and sort by provider, name, nearest known deadline, balance or counts. Summary statistics remain global. Each profile provides service management, manual dates, site bindings and supported API controls. Monitor cards retain hosting information, DNS suggestions, link/unlink controls and a shortcut to the profile. Accounts and services cannot be deleted while sites are linked. Confirm deletion explicitly. Multiple sites may share a service; separate customer accounts remain separate even with the same provider. DNS suggestions are advisory, not proof of hosting ownership. Enter an optional manual paid-until date; clearing it removes the date for all sites linked to that service.

For Beget shared hosting, create a separate API password in the provider panel if supported; do not disable two-factor authentication or reuse the main account password. Enter the account login when creating the account, then use the Beget API section to verify and connect the password. The adapter uses HTTPS POST for read-only account information and site listing. The daily synchronization runs per connected account, not per monitor. Failed requests retain the last successful snapshot. The displayed days to blocking are a provider forecast at the time of the check, not a contractual paid-until date. The manual date remains independent, and manual services without linked monitors are monitored too. Use the service's Find sites via API action to compare hostnames (including www aliases), then confirm each proposed binding. No automatic transfer or renewal is performed.

Telegram alerts use thresholds 30, 14, 7, 1 and 0 days, with durable deduplication per manual service/date or API account warning cycle. API readings with errors or older than 36 hours do not trigger new expiry alerts. The existing morning report includes counts of all accounts and services and distinct linked monitors (including paused monitors), separate manual-service and API-account status buckets, approaching deadlines and synchronization warnings. It does not make live API calls. Global Telegram enablement and the hosting notification category apply, including Relay mode.

API passwords are encrypted with AES-256-GCM using a separate 32-byte `hosting.key` in DATA_DIR and account-specific authenticated data. Never share or commit keys, passwords or database backups. Use HTTPS for the admin panel. The backup script copies the SQLite snapshot and available timestamped session, Telegram and hosting keys. Restore matching files under their original names while the service is stopped, with service ownership and private permissions. If a hosting key is missing while stored credentials exist, the API runner is disabled; restore the matching key. Do not overwrite or regenerate it. Keep an offline backup before migration. Hosting tables are additive; validate migration and restoration on a database copy before deploying.

Limitations: automatic monitoring supports Beget and SpaceWeb shared hosting, experimental Timeweb shared hosting and experimental REG.RU ISPmanager shared hosting and experimental FirstVDS VPS/VDS; other providers and service types use manual dates. Live Beget compatibility, production migration/restore, and actual Telegram delivery require smoke tests. The hosting dashboard is currently in the web UI, not the public read-only REST/MCP interfaces. No independent security audit has been performed.

### Quick setup: Beget, SpaceWeb, REG.RU and Timeweb

These instructions apply to shared hosting, not cloud/VPS APIs. Use the trusted HTTPS admin panel (or local loopback for development). Create a separate profile for each provider account. You do not need to configure provider secrets in `.env`.

| Provider | Required credential | Data available |
| --- | --- | --- |
| Beget | Hosting account login + separate API password | Balance, plan, days to predicted blocking, site suggestions |
| SpaceWeb | Login/password for one-time token acquisition, or an existing Bearer token | Balance, optional bonus balance, status, predicted blocking date, technical site suggestions |
| REG.RU (experimental) | Account login + alternative API password + permitted outbound server IP | Balance, ISPmanager hosting service IDs and available expiration dates |
| Timeweb (experimental) | Account login + AppKey + existing Bearer token, or one-time password authorization | Balance, available balance, monthly fee, plan expiration, remaining paid days and blocked status |

#### 1. Beget

**In the provider panel:**

1. Sign in at [cp.beget.com](https://cp.beget.com/).
2. Open account settings (**Настройки аккаунта → Ограничение доступа**), then locate the Beget API access controls.
3. Enable API authentication if the panel exposes that switch. Set a separate API password using the API password form.
4. Allow the function groups needed for `user/getAccountInfo` (account management) and `site/getList` (site management). Keep unrelated groups disabled. These groups may also permit write operations at the provider; Site Observatory itself calls only the two read methods.
5. Apply the changes. If IP restrictions are configured, allow the actual outbound IP of Site Observatory while retaining your own administrative access.

**In Site Observatory:**

1. Open **Хостинги → Создать аккаунт**, select Beget, and enter a descriptive profile name and the hosting account login.
2. Open **Управление Beget API**, enter the separate API password and click **Проверить и подключить**.
3. Verify that API is connected and that balance, plan and days to predicted blocking are displayed.
4. Create a local service of type **Виртуальный хостинг**. Use **Найти сайты через API** and confirm suggested monitor bindings, or link monitors manually.
5. Test **Обновить данные**. If authentication fails, check the account login, separate password, API permissions and IP restrictions. Do not disable 2FA or Passkey to work around an API error. If a necessary API permission cannot be enabled, contact provider support and use manual expiry dates in the meantime.

Official references: [account settings](https://beget.com/ru/kb/manual/nastrojki-akkaunta), [hosting API](https://beget.com/ru/kb/api/beget-api).

#### 2. SpaceWeb

**In the provider panel:**

1. Use an existing SpaceWeb shared-hosting account with credentials accepted by its API.
2. Consult the [official SpaceWeb API documentation](https://apidoc.sweb.ru/) for authentication requirements. An existing valid Bearer token can be used instead of the login/password flow.

**In Site Observatory:**

1. Create a SpaceWeb profile with a descriptive name and account login.
2. Open **Управление SpaceWeb API**. Enter the SpaceWeb login and password, then click **Получить токен и подключить**. The app requests a token from `notAuthorized/getToken`, validates it using billing information and stores only the encrypted token.
3. Alternatively, expand **У меня уже есть Bearer-токен**, enter the token itself without the `Bearer` prefix and click **Проверить и подключить**.
4. Verify balance, bonus balance if supplied, account status and predicted blocking date. Some accounts return no usable blocking forecast or account status; balance remains available, unknown status is displayed explicitly, and manual service dates are recommended. Unknown dates do not trigger expiry alerts. A zero balance during a trial does not by itself mean the service has expired.
5. Add a local shared hosting service and use **Найти сайты через API** to review technical-domain suggestions, or bind monitors manually. Suggestions currently cover the first requested page, not every custom domain.
6. If authentication fails, check credentials or replace the token. Do not disable provider security features. Disconnecting locally does not revoke a token at SpaceWeb.

#### 3. REG.RU (experimental)

**In the provider panel:**

1. Sign in to REG.RU and open [API settings](https://www.reg.ru/user/account/settings/api/). Look for the alternative API password and API IP access restrictions (the menu wording may vary).
2. Generate a separate alternative API password.
3. Add the public outbound IP of the host running Site Observatory to the permitted API addresses. For one IPv4 address, use its `/32` range if the form requests CIDR notation. Save the settings. When moving from a local machine or VPN to a VDS, authorize the VDS outbound address instead; do not assume the browser IP is the server IP.

**In Site Observatory:**

1. Create a REG.RU profile with the account login and a descriptive name.
2. Open **Управление REG.RU API**, enter the alternative password, and click **Проверить и подключить**.
3. Check the balance and the **Услуги REG.RU по API** list. An empty successful list and zero balance are valid.
4. For each matching local shared hosting service, open **Соответствие услуги REG.RU**, choose the remote service ID, and save. Bind website monitors to the local service. Manual dates remain independent.
5. Test **Обновить данные**. For `ACCESS_DENIED_FROM_IP`, verify the actual outbound IP; for `NO_AUTH`, verify login, alternative password and API settings. These provider errors may be summarized by the UI as an API operation failure.

Official reference: [REG.RU API IP configuration](https://help.reg.ru/support/partneram/reg-panel/nastroyka-reg-panel). The live validation so far covers authentication, zero balance and an empty list; nonempty hosting responses are tested using fixtures. Keep manual reminders until active-service compatibility is verified.

#### Common checks and maintenance

- Confirm **Подключён** and the timestamp of the last successful synchronization. Refresh manually to verify access. Automatic synchronization is approximately daily.
- Keep manual expiry dates if API data are unavailable. Failed or stale API data do not generate new expiry alerts. Enable Telegram globally to receive reminders and the daily report (09:00 by default).
- To replace credentials, verify the new password/token via the profile. To disconnect, confirm **Отключить API**; local services, manual dates and monitor bindings remain. REG.RU mappings also remain until explicitly removed.
- Keep `hosting.key` with the database backups. Never share credentials, tokens or keys. No provider renewal, purchase or payment is performed by these integrations.

### SpaceWeb (v0.9.6 Beta)

Select SpaceWeb when creating an account; a linked service is not required for billing synchronization. Open the SpaceWeb API section and choose either one-time login/password authorization or supply an existing Bearer token. The first option calls `notAuthorized/getToken` using the provider's documented JSON-RPC authentication API (https://apidoc.sweb.ru/); the password is transmitted through the trusted Site Observatory server to SpaceWeb and is not stored. Use HTTPS or the local loopback interface. The app verifies the returned or supplied token via `pay/index` before storing encrypted credentials. Automatic refresh never reuses the password. Token lifetime and read-only scope have not been established; treat it as a privileged secret, rotate if exposed, and replace it when authorization expires. Use a dedicated test account for development.

The adapter retrieves real balance, optional bonus balance, account status, predicted blocking date and days remaining. A zero balance during a trial does not by itself mean the account is blocked. The forecast is separate from the manual paid-until date. Refresh runs per linked account approximately every 24 hours; manual refresh and disconnect are available. Failed refreshes preserve the last successful snapshot, and the morning report marks failed or stale data. Disconnect removes locally stored credentials and billing snapshot; it does not revoke the provider token. The provider API calls are restricted to reading account information and technical site names, not changing services or making payments.

Technical domain suggestions use the first page of `sites/index` (20 requested records). Custom-domain discovery and complete pagination are not implemented. Confirm all suggested bindings manually. SpaceWeb has been tested with a trial account using standalone API requests; the integrated UI, paid-account response variations, token lifetime, and actual Telegram delivery require additional smoke tests.

The earlier SpaceWeb migration adds `hosting_spaceweb_details` without removing existing tables; v0.9.6 does not introduce a new schema migration. Keep `hosting.key` together with the database and other keys. Do not copy production data into an untrusted development environment.

### v0.9.6 release checklist

- Verify `/hosting` on desktop and mobile, both themes, search/filter/sort, profile expansion, localized dates (`DD.MM.YYYY`), and the unchanged ISO date inputs. Confirm that stale API readings do not determine deadline severity or balance ordering.
- Verify standalone accounts and manual services without linked monitors, protected account/service deletion, cross-account isolation and preserved monitor history.

- Run `go test ./...`, `go vet ./...`, and CI race tests/cross-builds.
- Test a new manual account, an existing Beget binding, and a SpaceWeb trial account. Verify one-time login/password authorization, a valid token, a rejected replacement, refresh, technical-domain suggestions, disconnect, and persistence after restart.
- Verify that a manual date stays unchanged after API connect/refresh/disconnect; check report and alert deduplication using a separate test Telegram destination.
- Check the animated brand indicator in light/dark mode and reduced-motion mode. It is decorative, not a live health signal.
- Test migration and restore on a database copy; verify executable SHA-256 and matching backup keys before upgrading a production instance.

CI also supplies separate `site-observatory-apikey-<os>-<arch>` archives with their own SHA256SUMS. On Linux, run the verified utility as the service user against the configured DATA_DIR, not the default relative directory. Stop the service before key provisioning and restart afterward. Never publish keys or tokens.

### REG.RU (v0.9.7 Beta — experimental)

1. In your REG.RU account API settings, configure a separate alternative API password and authorize the public outbound IP address of the machine running Site Observatory (not necessarily your browser's IP). Do not use the main account password or allow all IP addresses. A VPN or a move to a VDS may change the outbound IP.
2. In **Хостинги**, create a REG.RU account profile with its login. Open **Управление REG.RU API**, enter the alternative password, and select **Проверить и подключить**. No linked monitor or paid hosting service is required to verify access.
3. Review the saved balance and list of ISPmanager hosting services. A successful empty list and zero balance are valid, not evidence of an expired service.
4. To associate a local shared hosting service with a provider service, open **Соответствие услуги REG.RU**, choose its remote ID, and save. Mappings are explicit, unique per remote service within an account, and restricted to a fresh successful snapshot. Website monitors remain linked to local services. Manual dates are independent of API dates.
5. Use **Обновить данные** to refresh manually. Automatic refresh checks the queue every minute and attempts synchronization per connected account approximately every 24 hours. An error retains the last successful snapshot; data older than 36 hours or marked with a synchronization error do not generate new API expiry alerts.
6. Disconnecting API removes the saved encrypted password and provider snapshot, but preserves local services, manual dates, monitor bindings and remote-ID mappings. A missing remote service does not delete the mapping. Remove mappings and disconnect API before changing provider or login.

The client uses HTTPS POST against REG.API 2.0, restricted to `user/get_balance` and `service/get_list`. It stores the `prepay` balance and currency separately from individual service expiration dates. Only `srv_hosting_ispmgr` services are imported into the provider snapshot. Domains, SSL certificates, other service types, purchases and renewals are excluded. API password storage uses the existing AES-256-GCM vault and `hosting.key`. Preserve the key with the database; never include actual credentials in logs, screenshots or commits.

Telegram expiry alerts use thresholds 30, 14, 7, 1 and 0 days per account and remote service ID, including unlinked remote services, with persistent deduplication per expiry date. The daily report includes REG.RU account counts, individual service expiry buckets and synchronization problems. Manual reminders remain independent and may overlap with API reminders. Unknown or stale API dates do not trigger expiry alerts. The balance is informational; zero does not trigger an expiry alert.

**Validation boundary:** standalone live requests verified authentication, zero balance (`RUR`, `prepay: "0.00"`) and an empty service list. Nonempty service responses and date formats are exercised with synthetic fixtures, not a live paid hosting account. Provider response variations, service listing completeness, real service expiration semantics and integrated live UI behavior still require smoke tests. Do not rely on this experimental integration as the sole renewal reminder.

**Migration:** adds `hosting_regru_details`, `hosting_regru_services` and `hosting_regru_links` without replacing existing hosting tables. Test against a database copy and keep matching backup keys before upgrading.

### v0.9.7 release checklist

- Run `go vet ./...`, `go test -race ./...`, and CI cross-builds.
- On a local instance, connect the authorized REG.RU test account; verify zero balance, empty service list, no false expiry warnings, manual refresh and restart persistence.
- Exercise nonempty snapshots, mapping ownership, disappearing services, stale data and disconnected accounts with automated tests.
- Verify Beget, SpaceWeb, manual hosting services, profile controls and the animated brand indicator are unaffected.
- Check Telegram outbox and daily report using a separate test destination. Verify backup/restore and a live active REG.RU hosting account before relying on automatic deadlines in production.

### v0.9.8 — reduced slow-response notification noise

Ordinary slow checks appear in the web UI and the daily report rather than immediate Telegram messages. Critical response delay requires three consecutive successful checks at or above 3× the individual threshold while the monitor is UP. Recovery requires two consecutive successful checks at or below the normal threshold. Failed checks interrupt confirmation; DOWN/UP and mass-failure notifications are unchanged. The coefficient is fixed at three. A zero threshold disables slow monitoring; if the request timeout is shorter than the critical threshold, an actual timeout is handled by the normal availability monitoring instead.

The 24-hour report includes sites with recorded successful slow checks, peak latency, the historical threshold or threshold range, number of slow checks and the number of sites with confirmed critical delay. This includes sites that recovered before the report. Historical classification begins after upgrading; old checks do not contain recorded thresholds and are not retroactively classified. New additive tables `critical_slow_monitoring` and `slow_check_samples` preserve the existing ordinary slow state and check history. Sample retention follows check retention. Previously queued Telegram messages are not removed.

This combined release includes the experimental REG.RU integration from v0.9.7. Validate all three provider integrations and database backup/restore before production deployment. REG.RU active-service response compatibility remains unverified.

### v0.9.10 — hosting UX and monitoring improvements

- REG.RU: monitor details display the explicitly mapped service deadline and account balance. Stale or failed snapshots fall back to the manual deadline if available. A unique local/remote pair is preselected for explicit confirmation. With no unmapped local shared service, **Добавить из API** creates a local service and mapping atomically; it does not purchase hosting. Existing monitor bindings are retained.
- Hosting profiles provide next-step hints and provider API instructions. Monitor links jump to the specific local service. Beget and SpaceWeb retain account-level financial monitoring and explicit website matching.
- In **Техническая диагностика** on each monitor, use **Отключить проверку SSL** or **Включить проверку SSL**. Existing monitors default to enabled. Disabling skips the separate certificate probe, suppresses certificate warnings and excludes the certificate from the daily report. HTTPS request validation remains enabled, so invalid HTTPS may still cause an availability or SEO error. DNS, SEO and other monitors remain independent. Preference changes invalidate in-flight certificate snapshots and trigger an early diagnostic rescan.
- Mass network-failure Telegram notifications include the distinct affected registered domains, preserving the existing five-minute/three-domain heuristic. Long lists are split into messages. The list describes the detection-time snapshot, not proof of a shared cause.
- Sitemap scanning accepts valid Unicode paths that Go escapes, retains same-host/port/SSRF restrictions, and rejects malformed percent escapes. Existing snapshots are retained; URL normalization can produce a one-time change for previously accepted differently represented URLs. The Micro-Bond live sitemap needs a deployment smoke test.

Migration adds SSL preference and revision tables automatically. Preserve the SQLite database and matching hosting/session/Telegram secrets before updating. REG.RU has returned a real active service and expiry on a deployed account, but broader provider response compatibility remains experimental.


### Timeweb (v0.9.12 Beta — experimental)

This adapter targets the legacy virtual/shared hosting API, not Timeweb Cloud, VPS or VDS. Manual expiry tracking remains available without API access.

1. Request an AppKey from Timeweb support and confirm the applicable authentication requirements. See the [official virtual hosting API documentation](https://timeweb.com/ru/docs/publichnyj-api-timeweb/metody-api-dlya-virtualnogo-hostinga/). Do not weaken account security to enable monitoring.
2. Open **Хостинги**, create a Timeweb profile and enter the hosting account login.
3. In **Управление Timeweb API**, enter AppKey and an existing Bearer token, or use AppKey and password for one-time token acquisition. Use HTTPS or trusted loopback access. The password is not persisted; the AppKey and token are encrypted together using the existing hosting vault.
4. The adapter verifies the credentials using account status and finance endpoints before connecting. It reads only the required fields. Provider response bodies are not persisted or exposed in errors.
5. Create or retain local shared hosting services and bind monitors manually. Automatic website discovery is not implemented for Timeweb.
6. If API access is unavailable, enter a manual paid-until date on each local service. Manual dates are independent of API data and survive disconnection, credential replacement and failed synchronization.

The dashboard displays balance, available balance, monthly fee, plan ID, plan expiration date, remaining paid days and blocked status. Remaining fractional days are rounded down; the plan expiration date and remaining paid days are distinct provider fields. API billing is account-level; monitor details use it only for shared hosting services.

Refresh is attempted daily, or manually using **Обновить данные**. Failed requests preserve the previous successful snapshot; data older than 36 hours or marked with a synchronization error is not used for automatic expiry alerts. Replace expired credentials through the profile. Disconnecting removes local encrypted credentials and API snapshots, not provider tokens, manual dates, services or monitor bindings.

Telegram alerts use remaining-day thresholds 30, 14, 7, 1 and 0, plus a blocked-account state. Persistent deduplication prevents repeated alerts in the same threshold cycle. The daily report includes Timeweb account counts, remaining-day buckets and synchronization problems. Manual reminders are independent and may overlap with API reminders. Balance is informational and does not by itself trigger a deadline alert.

The additive SQLite migration creates `hosting_timeweb_details` linked to the existing billing table. Back up the database and matching `hosting.key` and other application secrets together before deployment.

Tests cover mocked HTTP responses, safe errors, token acquisition, snapshot retention, credential replacement, manual fallback, disconnect, alert thresholds, blocked status and stale data. Live Timeweb compatibility, token lifetime/scope and actual Telegram delivery remain unverified. Keep manual reminders until a successful live-account smoke test. No independent security audit has been performed.


### FirstVDS (v0.9.13 Beta — experimental)

The adapter reads the BILLmanager VDS list using HTTPS POST. It does not purchase, renew, restart or modify servers at the provider. Account balance is not implemented; cost and status are displayed as returned by the API, without assuming currency or billing period.

1. In **Хостинги**, create a FirstVDS profile with the account login. Prefer a dedicated technical account with minimum permissions if supported. Check the provider's API access requirements and permitted outbound IP, if applicable. Do not weaken account protection.
2. Open **Управление FirstVDS API**, enter the password and select **Проверить и подключить**. Use trusted HTTPS or loopback access. The password is encrypted using the existing hosting vault for subsequent authorization.
3. Review the server list, IDs, IP addresses, tariff, cost, status and available expiry dates. Refresh manually if needed; automatic synchronization is scheduled every 24 hours per account. Failed refreshes preserve the last successful snapshot, and failed or older-than-36-hour snapshots are not used for automatic expiry alerts.
4. Map existing local VPS/VDS services to remote IDs explicitly. If no unmapped local VPS/VDS remains, **Добавить из API** creates a local service and its mapping atomically. Bind monitors manually. Duplicate mappings are rejected. Disconnecting API preserves local services, manual dates, monitor bindings and mappings.
5. The monitor detail uses a fresh mapped API expiry when available, otherwise the manual date. Manual and API alerts remain independent and may overlap.

Telegram expiry thresholds are 30, 14, 7, 1 and 0 days per account and remote server ID, including unmapped remote servers. Daily reports include FirstVDS account counts, server expiry buckets and synchronization errors. Telegram transport is unchanged.

Migration adds FirstVDS snapshot and mapping tables without replacing existing tables. Back up the SQLite database and matching hosting/session/Telegram keys before deployment. Tests use synthetic BILLmanager JSON responses and temporary SQLite databases, including malformed responses, credential isolation, mapping guards, snapshot retention and alert deduplication. Live endpoint/authentication, response fields, date semantics, actual delivery and browser acceptance remain unverified. Keep manual reminders until a real account smoke test confirms correct dates. No independent security audit has been performed.


### v0.9.14 — Telegram storage failure hotfix

If delivery succeeds but SQLite cannot delete the outbox entry, the running worker retains its pending acknowledgement in memory and pauses network delivery. If persisting a failed delivery's retry schedule fails, it likewise pauses network delivery. Storage writes are retried at one-minute intervals; successful recovery resumes ordinary processing. Regression tests simulate both failures with SQLite triggers. Pending acknowledgement/retry state is in memory only: restarting the process or losing the HTTP response can still cause duplicate delivery. This is not an exactly-once protocol. Resolve disk exhaustion before deployment; monitoring database writes may also fail while storage is full. No provider data or backups are automatically deleted.
