# ScopeGaurd design and project requirements

ScopeGaurd helps one administrator review access to personal GitHub accounts and organizations on Free and Team plans. It runs on a machine the administrator controls. It inventories observable access, explains risk, and records reviews. The administrator makes remediation changes on GitHub.

## Decisions since the initial plan

| Area | Current requirement | Reason |
| --- | --- | --- |
| Authentication | Accept one dedicated read-only GitHub App with multiple installations. Never request a user PAT or OAuth grant. | Keep the audit independent of employee credentials. |
| Personal accounts | Discover the audit app's own installations. Provide manual records for other personal apps, OAuth apps and classic PATs. | Installation credentials provide limited visibility. An empty listing cannot establish that other apps are absent. |
| Setup | Require local sign-in. Route incomplete connections to Settings. Support manifest registration and direct App ID plus PEM entry. | Registration and installation are separate steps. A verified app may have no repositories yet. |
| Interface | Use a dark-only, GitHub-inspired interface on desktop and mobile. | Keep the same colors, navigation and risk labels regardless of device preferences. |
| Deployment | Default to loopback. Support a private HTTPS reverse proxy such as Tailscale Serve. | The public source repository and the private audit service have different audiences. |
| Collection | Use scheduled and manual REST scans. Keep webhooks optional and omit webhook configuration from the creation manifest. | A private service can scan without an inbound connection from GitHub. |
| Storage | Use SQLite in WAL mode, with JSON state and snapshots and a separate encrypted credential record. | A single process can manage small inventories without an external database. |

## System boundaries

```mermaid
flowchart LR
    Browser[Administrator] -->|HTTPS or loopback| Server[Go server and embedded React UI]
    Server -->|Settings and review changes| DB[(SQLite)]
    Server -->|Manual or scheduled| Scanner[Collector]
    Scanner -->|App JWT and installation tokens| GH[GitHub REST API]
    Scanner --> Policy[Risk and drift rules]
    Policy --> DB
    GH -. Optional signed events .-> Server
```

- The Go binary serves the Vite-built React and Tailwind bundle. The API checks the configured Host, a local session and, for browser mutations, the request Origin and a custom header. The GitHub manifest callback requires a one-use state value. Health checks and signed webhook deliveries have their own routes.
- The operator controls the data directory, local admin password and 32-byte master key. Only the app configuration and optional webhook secret are sealed with AES-256-GCM. Inventory, notes, activity, snapshots, drift and exports are sensitive plaintext. Protect the entire directory and back up the master key separately.
- Settings displays a key fingerprint. The server signs short-lived JWTs and obtains installation tokens in memory. It checks the app permissions before saving and again before scanning. Elevated permissions halt collection. Registration code exchange and token issuance are the only GitHub API POST operations.
- The browser submits the creation manifest directly to GitHub. The server exchanges the callback code. The administrator separately selects accounts and repositories on GitHub. An existing installation retains its GitHub-assigned name and ID across local branding changes.

## Coverage contract

| Surface | Evidence and limitations |
| --- | --- |
| GitHub Apps | Installation ID, slug, repository selection, grants and suspension. Query organization installations where allowed. List repositories for the audit app. Other apps' selected repositories can remain unknown. |
| Fine-grained tokens | Read organization approvals and pending requests, owner, expiry, permissions, selected repositories and last-use metadata where exposed. Never collect token values. |
| Deploy keys | Read repository key metadata, write capability and available last-use timestamps. Store the title and access attributes. |
| Actions | Collect organization and repository default workflow permissions, allowed actions, fork contributor approval and secret names and update times. Inspect workflow YAML, reusable workflow references, job permissions and latest runs. |
| Activity | Sample the latest page of events, pull requests, comments, deployments and check runs. Match bot logins or app slugs. Identify native, heuristic, webhook and manual evidence separately. Keep up to 50 last-use changes per record. |
| Attestations | Record an account, display name, review dates, ownership, justification and exemptions. Never paste credentials into names or notes. |

A workflow reference with a full 40-character commit hash counts as pinned. Local paths and Docker references are outside this rule. Analysis does not recursively expand workflows or evaluate expressions. GitHub can deny an endpoint or return an unsupported setting. Report the gap and keep unknown values visible.

## Scan lifecycle and persistence

1. Scan on connection, on demand and at the configured interval of 1–720 hours, defaulting to 24. Coalesce concurrent requests into one pending scan. Give each scan 45 minutes.
2. Paginate inventory endpoints. Use bounded in-memory ETag caching for eligible reads and honor rate-limit reset and retry headers. Schedule signed installation changes as full rescans. Signed activity events can advance an app's last observation.
3. Match records by account, kind and external identifier. Keep notes and manual records across scans. Score the current record and compare it with its previous version. Store additions, removals, new permissions, scope expansion, status changes and newly raised flags in the drift feed.
4. On a partial scan, preserve absent records as unverified. Only a complete scan removes missing automated records. Count every warning and retain the first 30 details. A failed scan leaves the previous inventory intact. Service shutdown must leave the previous scan timestamp intact.
5. Save current state and the snapshot together in a transaction. The schema version is in SQLite's user_version. The credentials table contains the sealed configuration. The state table contains current records, observations, drift events and scan status. The snapshots table keeps historical inventory. There is no automatic pruning of snapshots or drift events.

## Review policy

The highest applicable score determines severity. Re-evaluate time-based flags every minute and during collection. Dates use UTC.

| Severity | Score | Examples |
| --- | --- | --- |
| Critical | 95–100 | Administrative grants, write access to contents, workflows or Actions across all repositories |
| High | 80–94 | Writable deploy keys, write-default workflow tokens, unpinned actions with write access, non-expiring tokens, tokens stale for over 90 days |
| Medium | 40–79 | Other write access, stale apps and deploy keys, secrets older than 180 days, upcoming expiry within 14 days, overdue reviews |
| Low | Below 40 | Ordinary read access, active exemptions outside their expiry warning window |

An absent last-use timestamp falls back to the first observation or creation date. Staleness is a prompt to investigate. Manual reviews default to 90 days. An exemption requires a reason and may have an end date. Expired exemptions restore the underlying findings. Acknowledging drift leaves the risk score unchanged.

## Acceptance and follow-up

Run `make test` from a clean checkout. Verify both onboarding paths, desktop and mobile layouts, permission rejection, key redaction, session enforcement, signed webhook handling, pagination, rate limits, partial scans, policy thresholds and restart persistence. Smoke-test the non-root container and verify that the deployed browser origin matches APP_URL. Use [the setup guide](../../README.md) for the live installation check.

Future work includes distinguishing unsupported fork settings from permission errors, tracking coverage per endpoint so one failure does not delay unrelated removals, configurable history retention, and paginated inventory and drift queries. Enterprise audit logs, multiple administrator roles, write-based remediation and direct PAT authentication remain outside the current scope.
