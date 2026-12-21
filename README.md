# nostr-relay-khatru

[![CI](https://github.com/rzazo24/nostr-relay-khatru/actions/workflows/ci.yml/badge.svg)](https://github.com/rzazo24/nostr-relay-khatru/actions/workflows/ci.yml)

*[Leer en español](README.es.md)*

A small, general-purpose [Nostr](https://nostr.com/) relay written in Go with
[khatru](https://github.com/fiatjaf/khatru) and SQLite storage. It is open for
reading and writing — no accounts, no allow-list — with limits so that a single
client can't fill the disk or take it down.

It grew out of [hivescope-relay](https://github.com/rzazo24/hivescope-relay), a
single-purpose relay for a chat linked to Hive accounts (now discontinued),
keeping what was useful (rate limits, SQLite setup, Docker, backup) and dropping
everything specific to that chat.

**Public instance:** `wss://relay.hivescope.xyz` — open for reading and writing, with the
rate limits described below. Please be kind to it; if it gets abused, it will be tightened.

## What it does

- Speaks the core protocol and stores events in SQLite. Supported NIPs (and the
  relay's NIP-11 document advertises exactly these, no more): **1** (events, filters,
  subscriptions), **9** (deletions), **11** (information document), **13** (proof of work,
  only when enabled), **40** (expiration), **42** (authentication), **45** (`COUNT`), **50** (search: a plain
  "contains" over the content, newest first, no relevance ranking),
  **70** (protected events) and **77** (Negentropy sync), plus **86** (management API)
  when an owner is configured.
- Accepts any kind by default; optionally restrict it with `RELAY_ALLOWED_KINDS`.
- **Per-event limits**: content length (characters, not bytes), number of tags, size
  of each tag value, and how far in the future `created_at` may be. Old events are
  accepted on purpose so people can copy their history over.
- **Per-query limit**: every filter's `limit` is capped at `RELAY_MAX_LIMIT`
  (500 by default). See [the sqlite caveat](#the-sqlite-query-limit-caveat).
- **Per-IP rate limits** for events, subscriptions (REQ) and connections, using the
  real client IP from `X-Forwarded-For` (set by Caddy).
- Docker Compose with Caddy for automatic TLS, a self-contained Docker
  healthcheck, a safe SQLite backup script and an optional self-heal script.

### NIP-86: management API (moderation without redeploying)

Set `RELAY_PUBKEY` to your public key (hex) and use any NIP-86 client (signing with that
key, via NIP-98 HTTP auth) to change these lists on the fly — they are stored in the same
SQLite file and survive restarts:

- **Pubkeys**: `banpubkey` / `allowpubkey`. With at least one allowed pubkey the relay
  becomes **write-restricted**: only allowed pubkeys can publish (reading stays open) and
  NIP-11 says `restricted_writes: true`. Banning removes from the allowed list and
  vice versa.
- **Events**: `banevent` deletes the event if it's stored and refuses it from then on.
- **Kinds**: `allowkind` / `disallowkind` (a non-empty allow list means only those kinds).
- **IPs**: `blockip` / `unblockip`.
- **Info**: `changerelayname`, `changerelaydescription`, `changerelayicon`.

Only the owner can call it; without `RELAY_PUBKEY` the API is disabled. For NIP-98 to
verify the URL behind a proxy, Caddy's `X-Forwarded-*` headers are used, or set
`RELAY_PUBLIC_URL`.

### NIP-13: proof of work (anti-spam)

`RELAY_MIN_POW=N` requires every event's id to start with at least `N` zero bits **and**
to commit to that target in its `nonce` tag (so lucky ids without real mining don't
pass). Deletions (kind 5) are exempt. Off by default; ~20 bits costs a client a second or
so of CPU per event, which is nothing for a person and a lot for a spam bot.

### NIP-42: authentication and private messages

- The relay offers an `AUTH` challenge as soon as a client connects.
- **Private kinds** (`RELAY_PRIVATE_KINDS`, default `4` and `1059` — legacy DMs and NIP-17/59
  gift wraps): only the author and the recipient (`p` tag), authenticated, can read them.
  A query aimed only at those kinds gets `auth-required:` so the client authenticates and
  retries; a generic query (no kinds) is served **without** them, and live subscriptions
  never receive them. Publishing them needs nothing special (gift wraps come from throwaway
  keys).
- `RELAY_AUTH_REQUIRED=true` makes authentication mandatory for reading and writing.
- NIP-70 protected events (tag `["-"]`) can only be published by their authenticated author.

### NIP-77: Negentropy sync

Clients and other relays can reconcile their events with this relay without downloading
everything. A sync session is not limited by `RELAY_MAX_LIMIT` (that would make it
silently incomplete) but by `RELAY_MAX_NEGENTROPY_EVENTS` (100 000 by default).

## Running it

### With Docker (relay + Caddy with TLS)

```bash
cp .env.example .env      # set RELAY_DOMAIN and anything else you want
docker compose up -d --build
```

Point your domain's DNS at the server first; Caddy gets the certificate on its own.
The relay itself publishes no port on the host — only Caddy (80/443) is exposed.
Your relay is then at `wss://<RELAY_DOMAIN>`.

### Locally, without Docker

```bash
CGO_ENABLED=1 go run .    # listens on :3334, data in ./data/relay.sqlite
```

`CGO_ENABLED=1` and a C compiler are required: the SQLite driver
([mattn/go-sqlite3](https://github.com/mattn/go-sqlite3)) uses cgo.

## Configuration

Everything is an environment variable (see [`.env.example`](.env.example)); all are
optional except `RELAY_DOMAIN` when using Docker.

| Variable | Default | Meaning |
|---|---|---|
| `RELAY_LISTEN_ADDR` | `:3334` | Address the relay listens on |
| `RELAY_DB_PATH` | `./data/relay.sqlite` | SQLite file |
| `RELAY_NAME`, `RELAY_DESCRIPTION`, `RELAY_CONTACT` | | NIP-11 document |
| `RELAY_TAGS`, `RELAY_LANGUAGES`, `RELAY_POSTING_POLICY` | | NIP-11 `tags`, `language_tags` (comma-separated) and `posting_policy` (URL) — what relay directories use to classify the relay |
| `RELAY_PUBKEY` | | Owner's public key (hex): NIP-11 `pubkey` and the only one allowed to use NIP-86 |
| `RELAY_PUBLIC_URL` | *(deduced)* | Public https URL, for NIP-42/NIP-98 |
| `RELAY_ICON` | | Relay icon for NIP-11: an absolute URL, or a path like `/icon.png` (served by Caddy from `./static`) |
| `RELAY_MAX_CONTENT_LENGTH` | `65536` | Characters in `content` |
| `RELAY_MAX_EVENT_TAGS` | `2000` | Tags per event |
| `RELAY_MAX_TAG_VALUE_BYTES` | `1024` | Bytes in each tag element |
| `RELAY_MAX_FUTURE_SKEW_SECONDS` | `900` | How far ahead `created_at` may be (`0` = no limit) |
| `RELAY_ALLOWED_KINDS` | *(all)* | Comma-separated kinds; kind 5 (deletions) is always allowed |
| `RELAY_MAX_LIMIT` | `500` | Max events per filter |
| `RELAY_MAX_NEGENTROPY_EVENTS` | `100000` | Max events offered to a NIP-77 sync session |
| `RELAY_MIN_POW` | `0` | NIP-13 minimum difficulty in bits (`0` = off) |
| `RELAY_NEW_KEY_HOURS` | `0` | New-key trial period in hours (`0` = off): a key the relay sees for the first time cannot publish `RELAY_NEW_KEY_KINDS` (default `1,6,16,30023`: notes, reposts, long-form) until that many hours after it first appeared. Profile, lists, reactions and deletions always go through; the owner and the author allowlist are exempt. See [New accounts](#new-accounts) |
| `RELAY_AUTH_REQUIRED` | `false` | Require NIP-42 authentication to read and write |
| `RELAY_PRIVATE_KINDS` | `4,1059` | Kinds only their author/recipient can read (`none` = off) |
| `RELAY_EVENTS_PER_MINUTE` / `_BURST` | `30` / `60` | Events per IP |
| `RELAY_REQS_PER_MINUTE` / `_BURST` | `60` / `180` | Subscriptions per IP |
| `RELAY_CONNS_PER_MINUTE` / `_BURST` | `20` / `60` | Connections per IP |

An invalid value stops the relay at startup with an error naming the variable.

## Control panel (owner only)

`https://<RELAY_DOMAIN>/admin` is a control panel for the relay's owner: events stored (by kind), distinct keys, database size, open connections, a per-minute activity chart for the last hour, rejections (by reason and the latest ones) and the newest events with their (trimmed) public content, the moderation lists at a glance and the current configuration. 
**Server status** (cards): disk used (red from 85 %) and the age/size of the latest backup (red if older than 36 h or missing). The backup card needs `BACKUP_DIR` in `.env`, pointing at the folder `scripts/backup-db.sh` writes to; compose mounts it read-only and sets `RELAY_BACKUP_DIR`.

**Bunker signatures**: if you use HiveScope Bunker, set `BUNKER_JOURNAL_DIR` in `.env` to its `journal/` folder (for example `~/.hivescope-bunker/journal`); compose mounts it read-only and the panel shows what the bunker signed, refused and paired (never the content). Without it, the section does not appear.

**English / Spanish**: an **EN / ES** switch in the header (default: the browser's language, then remembered per browser) translates the whole panel, help included. The Spanish HTML/JS is the original; `static/admin/i18n.en.js` is the dictionary and `static/admin/i18n.js` the engine (see CLAUDE.md). The server's own Spanish strings (search summaries, action-history notes) are translated by pattern in the browser.

**Phone layout**: the panel adapts to a phone (iPhone Safari): no horizontal scrolling, 44 px touch targets and 16 px form fields (so iOS doesn't zoom on focus), multi-column tables turn into stacked cards, the help is a full-screen sheet, and the safe areas (notch / home bar) are respected. Each section folds by tapping its title (only *Actividad* starts open; the choice is remembered in `localStorage`; nothing folds on desktop). The rules live at the end of `static/admin/admin.css`; a Playwright test (iPhone 13 profile) guards them.

**Remote-signer login (NIP-46)**: besides a NIP-07 extension, the panel login accepts a remote signer such as Clave on iOS — no browser extension needed, so it works on a phone. The panel shows a `nostrconnect://` link, the signer approves and signs the same NIP-98 login event, and the key never leaves the signer. The handshake goes through **this relay and Clave's own (`wss://relay.powr.build`, listed as `data-extra-relays` in `static/admin/index.html` and allowed in the Caddyfile `connect-src`)** — Clave only receives requests in the background through its own relay — as kind 24133 events, NIP-44 encrypted, so the third-party relay sees nothing readable; the panel opens Clave with `https://clave.casa/connect/?uri=…` (or copy the `nostrconnect://` link into Clave › Connect); because a phone suspends the page while you approve in the other app, the relay keeps kind 24133 events **in memory for 10 minutes** (max 500, 16 KB each) and replays them only to a REQ that names the recipient with `#p`. That mailbox makes the relay answer `OK true` to unlistened ephemeral events instead of `mute: no one was listening`. The browser side is a small bundle of `nostr-tools` in `static/admin/vendor/` (rebuild with `scripts/build-admin-vendor.sh`).

**Own bunker login (`bunker://`)**: the same login also accepts the `bunker://` address of a NIP-46 signer you run on your own server (for example [hivescope-bunker](https://github.com/rzazo24/hivescope-bunker): key encrypted on disk, manual unlock, and a `panel` connection that signs only this address's login event). Paste it under «Log in with the address of my own bunker»; the panel presents itself with the address's secret, asks for the login event to be signed, and does not keep the address. Of the address's relays it uses only those the content policy already allows (this relay and `data-extra-relays`).

**Backup now** (link under the cards): downloads a consistent `.sqlite.gz` copy of the database on demand (`VACUUM INTO` over a separate read-only connection, so it's safe while the relay writes; same file name pattern as `scripts/backup-db.sh`, restorable with `scripts/restore-db.sh`). It contains everything the relay stores, private (encrypted) messages included — treat it as a secret. It's built in the browser's memory, so it's meant for databases up to a few hundred MB; one at a time; logged in the action history.

**Action history**: every owner action (bans, vetoes, rules, relay-info changes, panel logins/logouts, and anything done through NIP-86) is stored in the database with its full target and your note — the last 1 000 are kept, the panel shows 100.

**Noisiest keys**: a ranking of the keys with the most rejected *events* in the last 24 h (in-memory counters, reset on restart, 1 000 keys at most), with the full public key, the last kind, the most frequent reason, and *Ban* / *Search* buttons (your own key can't be banned). **Relay information** in *Moderation* now also edits `contact`, `tags`, `language_tags` and `posting_policy` (what directories read); changes override the `.env` values until you restore them.

**Search** (read-only): one box that understands what you type — an `npub`/64-hex key (events of that account plus a *key summary*: events stored, first/last seen, kinds, profile name, banned / allow-listed), a `note1…`/`nevent1…`/hex event id, the first 6+ characters of a key or id (the 8-character keys shown in *Rejections* are clickable), a small number (an event kind) or any text (case-insensitive match in the content of public events; private messages are never searched or shown) — with an optional kind filter and an optional date range (*Desde*/*Hasta*, whole local days, quick buttons for today / 7 / 30 days; the key summary isn't date-filtered), pages of 50 (*Cargar más*) and a total capped at 10 000. Results carry the same *Veto event* / *Ban key* buttons, and the key summary can ban or unban.

**Built-in help**: the *Ayuda* button (and the `?` next to each section) opens an explanation, in Spanish, of every number, chart, rejection reason, moderation list and configuration field, with a glossary of Nostr terms.

**Moderation from the panel** (applied at once and persisted): ban / unban a public key (hex or `npub`, optionally deleting its stored events), a write allow-list (with at least one key only those — and you — can publish; reading stays open), ban an event by id (`note1…`/`nevent1…`/hex — it is deleted and refused from then on), allow or disallow event kinds, block IPs, and change the relay's name, description and icon (or restore the configured ones). Quick *Ban key* / *Ban event* buttons sit next to each recent event. The owner is never locked out by these lists, and can't ban themselves. Each action is confirmed in the page and leaves a one-line audit entry in the relay log (`admin action=… target=<first 8 chars>`). The same lists are reachable through NIP-86 with any compatible client.

- **Login**: sign a NIP-98 request with the key in `RELAY_PUBKEY` using a NIP-07 browser extension (nos2x, Alby…). The server checks the signature (owner, this exact URL and method, less than a minute old, never reused) and exchanges it for a one-hour session in an `HttpOnly`, `SameSite=Strict`, `Secure` cookie. Login attempts are rate-limited. Without `RELAY_PUBKEY` the panel is disabled.
- **Privacy**: it never shows IP addresses, and it never shows the content of private messages (kinds 4, 13, 14, 1059). Rejections show only the first 8 characters of the pubkey. Activity history is kept in memory only (lost on restart).
- **Safety**: the page has a strict Content-Security-Policy (no inline script or style) and puts everything it receives into the page as text, never as HTML.

## New accounts

Nostr has no "account age": a key generated a second ago and one used for years look the same, and any event can be back-dated. All a relay can really know is **since when it has seen a key**. The relay records that (the time it *received* the first event that gets stored — never the event's own `created_at`, and never ephemeral events, so floods of throw-away keys do not fill the table). Keys that already had events when the feature was introduced get an approximate date from their oldest stored event.

- **Panel badge.** Events from a key first seen less than 24 hours ago carry a **new** label in *Recent events* and in search results — a hint when judging what a freshly created account publishes. The owner never gets it.
- **Optional trial period** (`RELAY_NEW_KEY_HOURS`, off by default). For that many hours after a key first appears, its notes/reposts/long-form posts (`RELAY_NEW_KEY_KINDS`) are refused with a clear `restricted:` message saying roughly how long to wait; its profile, lists, reactions and deletions are accepted, so a new account can still set itself up. The owner and the author allowlist are exempt. It is a speed bump, not a wall: someone who creates keys in advance simply waits, and honest newcomers are delayed too — so it is meant to be switched on only if drive-by posts from brand-new keys become a real problem. Stronger options (proof of work with `RELAY_MIN_POW`, an author allowlist through NIP-86) are described above.

## Long-term statistics

The activity chart has **60 min / 24 h / 7 d / 30 d / 90 d** tabs. The 60-minute view is live and in memory; the longer ones are persisted in the relay's SQLite file as **hourly counters** (`activity_hourly`: events saved, ephemeral, rejected — in total and by reason — and authentications, plus the maximum of open connections, database size and stored events seen each hour), flushed every minute, **added** (so a restart in the middle of an hour doesn't overwrite anything) and kept for a year. Under the chart there is a summary of the period with the growth of the database and of the stored events — handy to forecast disk use. Only counters are stored: never content, keys or IP addresses. History starts the day the feature was deployed.

## Landing page

Opening the relay's URL in a browser shows a small presentation page (`static/index.html`, `landing.css`, `landing.js`; no external dependencies): the relay's name, icon and description, its `wss://` address with a copy button, the supported NIPs, the limits and the rules, in English and Spanish (the EN/ES choice is remembered in the browser's `localStorage`; without a choice, the browser's language wins). It fills itself in from the relay's own NIP-11 document, so it is always up to date. Caddy serves it only to plain `GET`s of `/` — Nostr clients (`Accept: application/nostr+json`), WebSockets and NIP-86 `POST`s still reach the relay untouched.

**Public statistics.** The landing page also shows an *Activity* section: events stored, different authors, connections right now, events accepted and blocked in the last 24 hours, a chart of events per hour (stored vs ephemeral) and the most common event types. The numbers come from `GET /stats.json`, which needs no login and is cached for 30 seconds. It contains **only aggregates** — no keys, no IP addresses, no content, no rejection reasons, and private message kinds (4, 13, 14, 1059) are left out of the per-type breakdown. If the endpoint is unreachable the section simply does not appear. Anyone can read the same JSON (it sends `Access-Control-Allow-Origin: *`).

To make the description bilingual, write it as `English text | Texto en español` in `RELAY_DESCRIPTION`: every client shows both, and the landing page shows the one matching the chosen language.

## Relay icon

Clients show the NIP-11 `icon`. Put a square image (PNG/JPG/WebP, ~512×512, small) in `static/`, set `RELAY_ICON=/icon.png` and Caddy serves it at `https://<RELAY_DOMAIN>/icon.png` (the `static/icon.png` and `static/icon.svg` here are the ones used by the public instance). Prefer PNG: many native apps can't render SVG. NIP-86's `changerelayicon` overrides it live.

## Data retention

**Expiring events (NIP-40).** An event whose `expiration` has passed is never served, even before it is deleted. The chat's rooms with history (kinds `4201` message and `4203` reaction, see [nostr-ephemeral-chat](https://github.com/rzazo24/nostr-ephemeral-chat)) are only accepted with an `expiration` at most 7 days ahead, one 32-hex room tag and, for reactions, one message id; their expired events are swept every 5 minutes (`chat-expired deleted=…` in the log), independently of khatru's own hourly sweep.

An open relay accumulates events forever unless you tell it otherwise. `RELAY_RETENTION_DAYS=N` makes a background pass (an hour after start, then hourly, at most 20 000 deletions per pass) delete **regular** events older than `N` days: notes, reactions, reposts, deletion requests, direct messages… It never deletes what describes an account's *current state* (profiles, contact lists, relay lists and other replaceable/addressable kinds — one per account and kind) nor anything published by the owner (`RELAY_PUBKEY`). `0` (the default) keeps everything. Each pass that deletes something logs `retention deleted=… scanned=…`. The control panel shows the setting and a *events per day* chart to judge the growth rate. `RELAY_GIFTWRAP_RETENTION_DAYS=N` sets a separate, shorter limit for encrypted private messages (kind 1059) not addressed to the owner: they tend to be most of the database's size. The production instance uses 180 days, and 30 for those messages.

## Restoring a backup

Backups (`scripts/backup-db.sh`, nightly in cron) are consistent SQLite copies. To restore one:

```bash
docker compose stop relay
./scripts/restore-db.sh ~/backups/nostr-relay-khatru/nostr-relay-khatru-<timestamp>.sqlite.gz
docker compose up -d relay
```

The script checks that the backup decompresses and passes SQLite's `integrity_check`, refuses to run while a container uses the volume, saves the *current* database as `pre-restore-<timestamp>.sqlite.gz` (in case you picked the wrong backup), then swaps the file in and removes the stale `-wal`/`-shm`. It asks you to type `restaurar` unless you pass `--yes`. To **rehearse** without touching production, restore into a scratch volume: `VOLUME_NAME=restore-test ./scripts/restore-db.sh <backup.gz> --yes`, then boot a relay on it (`docker run -d -v restore-test:/app/data <image>`). That rehearsal was done on 2026-09-30: a real backup restored, the relay booted on it and served its events.

## Deploying

`./scripts/deploy.sh` rebuilds the image stamping the git version (`git describe --tags --always --dirty`) into the binary — it shows in NIP-11 `version`, the control panel and the landing page — and recreates the relay; add `--caddy` after editing the Caddyfile or `.env`. Caddy also sends `Strict-Transport-Security` (HTTPS only, one year).

## Operations

- **Backups**: `./scripts/backup-db.sh` makes a consistent copy with `sqlite3 .backup`
  (safe while the relay is writing) into `~/backups/nostr-relay-khatru`, keeping 14
  days. Schedule it with cron yourself, e.g. `17 3 * * * /path/to/scripts/backup-db.sh`.
- **Configuration**: `./scripts/backup-config.sh` saves what is not in git (`.env`, `sites/*.caddy`, crontab, firewall and the
  paths listed in `~/.config/backup-config/include.txt`). It refuses if it finds a key inside.
- **Signer on the same machine (optional)**: with `BUNKER_STATUS_CMD` the check also alerts when a hivescope-bunker is stopped or locked (after a restart it starts locked), without ever restarting it.
- **Self-heal (optional)**: `./scripts/healthcheck.sh` restarts the containers after
  repeated failures. It is never installed automatically; read its header first.
- **External alerts (optional)**: the script can also ping a monitoring service — set `PING_URL` (called each time the relay answers; a service like healthchecks.io emails you when the pings *stop*, which also covers the whole server going down) and, optionally, `PING_FAIL_URL` (called once `ALERT_THRESHOLD` failures in a row have happened — 2 by default, the same moment it would restart — to alert sooner; a single blip sends nothing). An unreachable monitor never breaks the check. Or point an outside HTTP monitor (UptimeRobot…) at `https://<RELAY_DOMAIN>/`, which answers 200.
- **Logs**: `docker compose logs -f relay`. The relay logs what it *rejects* (`reject event kind=1 pubkey=ab12cd34 reason="rate-limited: …"`, at most 5 lines per reason per minute) and, when there was activity, a one-line summary per minute (`stats … saved=12 rejected=3 [rate-limited=3]`). It never logs content or IPs, only the kind, the first 8 characters of the pubkey and the reason — handy to see why a client (say Damus) is being refused.

## Caveats worth knowing

- **The sqlite query limit.** The `eventstore/sqlite3` backend silently caps every query at
  100 events unless you configure it — a client asking for `limit: 500` gets 100 with no
  error — and fails the whole query if a filter has more than 10 kinds or 100 tag values. The
  server raises both (100 kinds, 500 tag values). The server raises the backend's cap and applies the real
  limits itself (`RELAY_MAX_LIMIT`, or `RELAY_MAX_NEGENTROPY_EVENTS` in sync sessions); the smoke
  test checks that `limit: 500` really returns 130 events.
- **go-nostr must be ≥ 0.52.** khatru v0.19.1 depends on go-nostr v0.51.8, whose NIP-77 message parser
  is broken (it never recognizes `NEG-OPEN`, so sync hangs). `go.mod` pins v0.52.1, where it works;
  don't downgrade it. An integration test syncs 350 events to catch this.

## Development

```bash
CGO_ENABLED=1 go build ./... && CGO_ENABLED=1 go vet ./... && CGO_ENABLED=1 go test ./...
# internal/server has integration tests that start a real relay (NIP-13/42/70/77/86)

# end-to-end smoke test against a running relay (Node + nostr-tools). The volume test
# publishes 130 events, so start the relay with high rate limits:
RELAY_EVENTS_PER_MINUTE=1000 RELAY_EVENTS_BURST=1000 RELAY_REQS_PER_MINUTE=1000 RELAY_REQS_BURST=1000 go run . &
cd test && npm install && RELAY_URL=ws://localhost:3334 npm test

# control panel tests: real relay binary + headless Chromium (Playwright), simulated nos2x
cd test/panel && npm install && npx playwright install chromium && RELAY_BIN=../../nostr-relay-khatru npm test
```

See [`CLAUDE.md`](CLAUDE.md) for how the code fits together.

## License

[MIT](LICENSE)
