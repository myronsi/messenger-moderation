# Messenger moderation

Moderation service and console for Messenger: staff accounts, review of reports, decisions with reasons,
cases, service status and statistics. Plan and decisions: `moderation-console-plan-2026-11.md` (operator's
planning folder), section 0 "Architecture v2".

## Layout

| Path | What |
|---|---|
| `cmd/moderation` | The program: `serve` (default), `migrate`, `create-staff`, `stats-rerun` |
| `internal/config` | Environment configuration, validated on start |
| `internal/db` | PostgreSQL pool and embedded migrations (`internal/db/migrations`) for the `moderation` database |
| `internal/staff` | Staff accounts: Argon2id passwords, required TOTP, 12-hour sessions, roles `admin` and `moderator`, sign-in rate limit |
| `internal/audit` | Append-only audit log (rows can only be deleted after 2 years; enforced by a database trigger) |
| `internal/appdb` | Read-only connection to the Messenger database (`appdbtest` holds the copy of the Messenger tables the tests use) |
| `internal/review` | Review queue, account page and account search; every call writes a data-access row to the audit log |
| `internal/httpserver` | HTTP API under `/api`, security headers, same-origin check for changes, console files with SPA fallback; `RequireStaff` and `RequireAdmin` for new routes |
| `internal/messenger` | Client for messenger-back's internal API (`/internal/v1`): set status, dismiss reports, hide or unhide packs, delete accounts, pack images, channel actions, the tag blocklist and reported files |
| `internal/decisions` | Staff actions with a guideline rule and a text for the user, each audited with before and after; cases list and confirm or reverse; pack pages |
| `internal/content` | Reported messages and groups: list (one row per reported item), the report page with the copy taken at report time, remove a message through Messenger's internal API, close without action; every view and decision audited |
| `internal/channels` | Staff actions on whole channels through Messenger's internal API (suspend, remove or allow the public name, 18+ mark, remove topics) and the tag blocklist; every view and change audited |
| `internal/cases` | Cases with a 72-hour deadline, opened by a watcher every minute for automatic restricted or suspended levels, packs hidden after reports (last 30 days) and users' requests for a review by a person |
| `internal/notices` | Notices of illegal content that arrived by email: entered by staff as cases, decided with an outcome, and the decision emailed to the notifier when they gave an address |
| `internal/status` | Status checks every minute, incidents after 3 failures, monitoring gaps, email alerts, `/status.json` (public) and `/api/status` (admins), daily uptime |
| `internal/stats` | Daily statistics: job, `GET /api/stats` (with CSV) and `GET /api/stats/today` ([docs/statistics.md](docs/statistics.md)) |
| `internal/retention` | Daily deletion of data past its retention period |
| `internal/testdb` | Test helper: a fresh schema per test in the test PostgreSQL |
| `console/` | The console UI; its build output in `console/dist` is embedded into the program |

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | required | The `moderation` database, owned by the service |
| `ENCRYPTION_KEY` | required | 32 random bytes, base64 (`openssl rand -base64 32`); encrypts TOTP secrets |
| `PUBLIC_ORIGIN` | `http://localhost:8090` | The console's origin, for example `https://moderation.messenger.viserix.com`; changes from any other origin are refused |
| `HTTP_ADDR` | `:8090` | Listen address |
| `APP_ENV` | `development` | `development`, `test` or `production` (production needs an https origin) |
| `STAFF_SESSION_TTL` | `12h` | How long a staff session lasts |
| `TRUST_PROXY` | `false` | Use `X-Forwarded-For` for the client address (set behind nginx) |
| `CONSOLE_DIR` | empty | Serve the console from a folder instead of the embedded build (development) |
| `MESSENGER_INTERNAL_URL`, `MESSENGER_INTERNAL_TOKEN` | empty | messenger-back's internal API (`docs/internal-api.md` there) |
| `MESSENGER_READ_DATABASE_URL` | empty | Read-only user on the Messenger database; without it the queue, account pages and search answer `503`, and no daily statistics are written |
| `ENVIRONMENT_NAME` | `development` | `development`, `staging` or `production`; shown as a coloured badge in the console |
| `MESSENGER_API_READY_URL` | empty | The API readiness address, for example `http://api:8080/readyz`; checks the API and every store behind it |
| `MESSENGER_WORKER_HEALTH_URL` | empty | The worker health address, for example `http://worker:8081/healthz` |
| `LIVEKIT_HEALTH_URL` | empty | LiveKit, when calls are on |
| `CHECK_INTERVAL` | `1m` | How often the status checks run |
| `STATUS_CORS_ORIGINS` | empty | Sites allowed to read `/status.json`, for example the help site |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` | port 587 | Mail server for alerts and for replies to notifiers; without `SMTP_HOST` and `SMTP_FROM` no reply is sent and the console says to reply by hand |
| `ALERT_EMAIL` | empty | Where incident alerts go; needs `SMTP_HOST` and `SMTP_FROM` |

## Messenger database access

The service opens the Messenger database with `default_transaction_read_only=on`. The queue, account page and
search read only these columns, so this is the smallest grant for `moderation_reader` (see `docs/deploy.md`);
column grants keep `password_hash` and other private fields out:

```sql
GRANT SELECT (id, username, display_name, bio, created_at, last_seen_at) ON users TO moderation_reader;
GRANT SELECT ON user_reports, user_moderation, user_moderation_events TO moderation_reader;
```

## API

All routes need a staff session (cookie `mod_session`); moderators and admins may use them.

| Route | What | Audit action |
|---|---|---|
| `GET /api/queue` | Accounts with reports newer than the last staff review, or a restricted or suspended status set after it; most urgent first (status level, newest report that counts, score). Query: `status` and `reason` (comma-separated), `opened_after`, `opened_before` (RFC 3339, when the account entered the queue), `limit` (1 to 100, default 50), `cursor` | `queue.viewed` with the listed user IDs |
| `GET /api/users/{id}` | Profile, current status with probation and appeal block, status history, all reports with reporter, reason, note, context, weight and profile snapshot | `user.viewed`, target `user` |
| `GET /api/users?q=` | Up to 20 accounts by username prefix, display name or ID (at least 2 characters or an ID; a leading `@` is ignored) | `users.searched` with the query and the user IDs |
| `GET /api/content-reports?state=open\|decided` | Reported messages, groups and message requests, newest first, one row per reported item with the number of reports on it; withdrawn reports are left out | `content_reports.viewed` with the report IDs |
| `GET /api/content-reports/{id}` | One report with the copy (the reported message and up to 5 visible messages before and after it, or the group's name, description and picture; for a message request (`kind` `request`, `chat_id` 0, `message_id` the request ID) the request's first message, with its text only when the recipient sent it and Messenger verified it against the request's franking commitment; needs messenger-back with B14, contract 2.1.0-alpha.80), the other reports on the same item and the decision. In an end-to-end encrypted chat each message is marked `encrypted`; its text is there only when the reporter sent it and Messenger verified it against the sender's franking stamp (`verified`). An encrypted message without `verified` shows no text, poll, location or contact, neither in the console's copy ("Encrypted: no verified text in this report") nor in the list excerpt. For a reported encrypted media message, `files` lists the files Messenger keeps for it (`GET /internal/v1/content-reports/{id}/files`) with their check state `checking`, `verified` or `failed`; `files_unavailable` is true when Messenger could not be asked. When the report is decided but Messenger still keeps files (the release after the decision failed), opening the report tries the release again; if it fails again `release_pending` is true and the files stay listed | `content_report.viewed`, target `content_report` |
| `GET /api/content-reports/{id}/files/{n}` | One verified reported file, decrypted by Messenger. Sent with `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'` and `no-store`; inline only for listed image, video and audio types, everything else (SVG included) as an `application/octet-stream` attachment. `409 not_verified` for a file that is checking or failed. The stream from Messenger ends after 10 minutes, so a hung upstream does not hold the request. A single `Range` (`bytes=N-M`, `bytes=N-`, `bytes=-N`) is passed to Messenger and answered `206` with `Content-Range`, or `416` past the end, so a video seeks without downloading the whole file; other `Range` values get the whole file. Needs messenger-back with B5 (contract 2.1.0-alpha.72); ranges need messenger-back with L39 | `content_report_file.viewed`, target `content_report`, with `n`, `attachment_id`, `kind`, `content_type`; once per staff member, report and file within 10 minutes, so seeking and replaying do not add rows |
| `POST /api/content-reports/{id}/remove` | `{reason_code, reason_text}`: only for `kind` `message`; removes the reported message in Messenger (`POST /internal/v1/chats/{chat}/messages/{message}/remove`); members see "Removed by moderation", the sender gets the rule and the text | `message.removed`, target `message` (`chat:message`). Then releases the reported files of every report on the item (`DELETE /internal/v1/content-reports/{id}/files`) |
| `POST /api/content-reports/{id}/dismiss` | `{note?}`: closes the item without action; nobody in Messenger is told. For a message report it then releases the reported files as on removal | `content_report.dismissed`, target `content_report` |

Staff decisions arrive with M2; until then no account counts as reviewed.

### Channels

Channels are looked up by chat ID (from a content report); the read-only Messenger connection cannot read chat names.
These routes need messenger-back with `/internal/v1/channels` (contract 2.1.0-alpha.64).

| Route | What | Audit action |
|---|---|---|
| `GET /api/channels/{id}` | The channel (name, public name, category, tags, 18+ marks, suspension, public name lock) and its staff actions | `channel.viewed`, target `chat` |
| `POST /api/channels/{id}/actions` | `{action, reason_code, reason_text?, category?, tags?}`. `action`: `suspend`, `unsuspend`, `remove_public_name`, `unlock_public_name`, `mark_sensitive`, `unmark_sensitive`, `remove_topics` (needs `category: true` or up to 5 `tags`). Answers `{channel, changed}` | `channel.<action>`, target `chat`, with the channel after the change |
| `GET /api/channel-tags/blocked` | `{tags}`: blocked tags with who blocked them and when | none |
| `PUT /api/channel-tags/blocked/{tag}` | Blocks the tag and removes it from every channel; answers `{tag, removed_from_channels}` | `channel_tag.blocked` |
| `DELETE /api/channel-tags/blocked/{tag}` | Allows the tag again; answers `{removed}` | `channel_tag.unblocked` |

### Cases, review requests and notices

| Route | What | Audit action |
|---|---|---|
| `GET /api/cases?state=open\|decided&kind=` | Open cases by deadline, or decided cases newest first. `kind`: `account_status` (automatic heavy level), `pack_hidden`, `review_request` (with `request_text`), `notice` (with `notice`: notifier, contact email, what, where, why illegal, received time, outcome, email state) | `cases.viewed` |
| `POST /api/cases/{id}/confirm`, `POST /api/cases/{id}/reverse` | For a review request: keep the account's current status, or set a lower one, as a decision by a person with a rule and a text the user sees in the app | `user.status_set` |
| `POST /api/notices` | Enter a notice that arrived by email: `notifier_name`, optional `notifier_email`, `content`, `location`, `explanation`, `received_at` (RFC 3339, within the last year), optional `user_id`; the deadline is 72 hours after `received_at` | `notice.created` (no email address in the log) |
| `POST /api/cases/{id}/notice-decision` | `outcome` (`action_taken` or `no_violation`), `reason_code`, `reason_text` (sent to the notifier). Answers `mail_state`: `pending` (sent within a minute, retried with growing delays, `failed` after 6 attempts), `none` (no address) or `skipped` (no SMTP) | `notice.decided` |
| `GET /api/notices/settings` | `{"mail_enabled"}` | none |

Review requests are read from Messenger's `account_review_requests`. A request closes in Messenger when the
status returns to `good` on its own; the watcher then closes its case as superseded. Any status decision on the
account (from the case or the account page) closes its open review request case. Act on the account of a notice
from the account page first, then record the notice's outcome.

## Commands

```sh
go run ./cmd/moderation migrate
go run ./cmd/moderation create-staff -role admin <username>
go run ./cmd/moderation create-staff -role moderator -confidentiality-signed 2026-11-19 <username>
go run ./cmd/moderation stats-rerun -from 2026-11-18 -to 2026-11-18
go run ./cmd/moderation
```

`create-staff` reads the password from `STAFF_PASSWORD` or the first line of standard input and prints the
TOTP secret once. Moderators need the date of their signed confidentiality promise.

## Console

```sh
cd console
npm install --prefer-offline
npm run dev
```

The dev server proxies `/api` to `http://localhost:8090`. `npm run build` writes `console/dist`, which the Go program embeds. Checks: `npm run typecheck`, `npm run lint`, `npm test`.

## Tests

The tests use the test PostgreSQL that `messenger-back` starts with `sh scripts/test-deps.sh`; each test
creates its own schema and drops it afterwards.

```sh
set -a; . ../messenger-back/.env.test; set +a
go test ./...
golangci-lint run ./...
```
