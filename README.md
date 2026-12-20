# Lanpaper

> **One permanent link. Any content. Change it anytime.**

Create a link such as `https://your-server/tv` and assign an image or video to
it in the admin panel. You can change the content later without changing the
link, which is handy for digital frames, smart TVs, kiosks and other displays.

## Features

- **Stable named links.** The content can be JPEG, PNG, GIF, WebP, AVIF, BMP, TIFF,
  MP4 or WebM, and can be swapped at any time.
- **Version history and rollback.** Replacing a file archives the previous one
  (three versions and a 512 MB global budget by default). Old versions stay
  reachable as `/{name}?v=2` and can be restored in one click — the rollback
  itself is archived, so it can be undone.
- **Playlists and rotation.** Several files can sit behind one URL: append them
  with `mode=append`, address one with `/{name}?i=2`, and let the link switch
  between them every N seconds, sequentially or at random. Rotation is derived
  from the clock, so it needs no worker, no state and no extra I/O.
- **Publishing without the admin login.** `PUBLISH_KEYS` accepts API keys that
  may only upload media and create links — never rename, re-scope, roll back,
  list or delete. `autoCreate=1` creates the link and pushes its first file in
  a single request, which is what a webhook or a cron job needs.
- **Readable from other origins.** `CORS_ORIGINS` allows selected sites to fetch
  public media with JavaScript, and `ALLOW_EMBED=true` lifts the framing
  restrictions for public media only (the admin panel stays unframable).
- **Three ways to add media:** upload a file, fetch a public HTTP(S) URL, or
  pick a file from a server-side gallery directory.
- **Image processing:** thumbnails, optional compression and scaling, and a
  lossless mode that keeps the original bytes. Memory stays bounded (about
  50 MB peak for a 24-megapixel photo) and is returned to the system after
  each upload. Both downscales are box averages over raw pixel rows, so a
  24-megapixel photo costs a few hundred milliseconds of CPU instead of
  several seconds.
- **Per-link access levels:** `public`, `local` (LAN only), `token` (secret
  URL) and `auth` (admin only). Media is stored outside the static web root.
- **Admin panel** (installable PWA) with gallery-style previews, search,
  filter chips with counts, sorting, pinning, drag-and-drop, five muted accent
  palettes, light and dark themes, export/import of the link list and six
  languages (EN, RU, DE, FR, IT, ES). The library is drawn in chunks of 12 with
  a "Show more" button, and a failed request gets its own state with a retry
  button instead of an empty list. App icons, portrait and panoramic images are
  shown whole instead of cropped; video previews play only while visible. A
  per-link panel manages media (a file from the device — pre-compressed in the
  browser — a remote URL or a file already on the server), versions with
  rollback, playlist items with rotation, and access levels with counters.
- **Light on resources:** about 10 MB of RAM when idle, gzip for text
  responses, media revalidated with `304` instead of downloaded again, and
  about 60 KB of self-hosted WOFF2 fonts. Archived versions are moved, not
  copied, and per-link access counters live in memory only.
- **Security:** a sign-in form with an HttpOnly session cookie (Basic Auth for scripts), optional TOTP two-factor sign-in, a brute-force
  lockout that passwords and one-time codes share, CSRF protection,
  strict security headers, an optional `ALLOWED_HOSTS` allowlist that closes
  DNS rebinding against `local` links, SSRF-safe downloads and rate limits.
  Publish keys are stored as SHA-256 digests, share the login lockout budget
  and are never written to `config.json`. Destructive admin actions (delete,
  rename, access-level change, token rotation, rollback, two-factor changes)
  leave structured audit events with the client address. A panicking handler
  is answered with a clean `500` and logged with its stack, so one bad
  request cannot take the process down.
- **Deployment:** a single static binary in a small non-root Docker image,
  with optional built-in TLS (`TLS_CERT_FILE` + `TLS_KEY_FILE`),
  HTTP/HTTPS/SOCKS5 proxy support for outbound downloads, health and readiness
  probes, graceful shutdown, and a `robots.txt` that keeps crawlers off mutable
  media URLs. See [deployment](docs/DEPLOYMENT.md) and the tested
  [disaster-recovery runbook](docs/DISASTER_RECOVERY.md).

## Quick start

### Docker Compose

```sh
cp docker-compose-example.yml docker-compose.yml
read -rsp 'New admin password: ' ADMIN_PASSWORD; echo
printf '%s' "$ADMIN_PASSWORD" | docker run --rm -i ptabi/lanpaper:latest hash-password | \
  sed 's/^/ADMIN_PASSWORD_HASH=/' > .env
unset ADMIN_PASSWORD
chmod 600 .env
mkdir -p data && sudo chown 100:101 data   # the container runs as uid 100 / gid 101
docker compose up -d
```

Open <http://localhost:8080/admin> and log in as `admin` with the generated
password from `.env`.

- The hardened example binds port 8080 to loopback for a local HTTPS reverse
  proxy (see [SECURITY.md](SECURITY.md#reverse-proxy-examples)). Deliberately
  change the binding only for a firewalled LAN deployment.
- Keep `.env` private; Git ignores it.
- Release images carry digest-bound SBOM/provenance attestations and a keyless
  signature; see [verification instructions](docs/SUPPLY_CHAIN.md).

### Docker run

```sh
: "${ADMIN_PASSWORD_HASH:?Set a generated Argon2id PHC hash first}"
mkdir -p data && sudo chown 100:101 data
docker run -d --name lanpaper -p 127.0.0.1:8080:8080 \
  --read-only --tmpfs /tmp:rw,noexec,nosuid,size=64m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true \
  --pids-limit 128 --memory 1g --cpus 2 --stop-timeout 35 \
  -e ADMIN_USER=admin -e ADMIN_PASSWORD_HASH="$ADMIN_PASSWORD_HASH" \
  -e GOMEMLIMIT=768MiB \
  -v "$(pwd)/data:/app/data" ptabi/lanpaper:latest
```

The `chown` is needed for bind mounts on Linux. It is not needed for Docker
named volumes or Docker Desktop.

### Build from source

You need Go 1.26 or newer (preferably the latest patch release). No C compiler
is required: WebP encoding is pure Go and AVIF decoding uses an embedded WASM
module. AVIF's JIT needs executable anonymous memory on supported platforms;
see the [systemd hardening notes](docs/DEPLOYMENT.md#systemd-binary).

```sh
go build -trimpath -o lanpaper .
# Reads one password line from stdin. Use a private console or a secret-store pipe;
# do not put the password in argv or shell history.
ADMIN_PASSWORD_HASH="$(./lanpaper hash-password)"
export ADMIN_PASSWORD_HASH
ADMIN_USER=admin ./lanpaper
```

If credentials are missing, **admin routes return HTTP 503**; they are never
made public. To use an external authentication proxy instead:

1. Explicitly set `DISABLE_AUTH=true`.
2. Block direct access to the backend.
3. Enforce authentication on `/admin` **and** `/api/*` at the proxy.

Public links and `/health` stay reachable without admin credentials.

## Usage and access control

1. Create a name, e.g. `bedroom`, in `/admin`.
2. Upload a file, enter a public URL, or pick a file from `EXTERNAL_IMAGE_DIR`.
3. Open `https://your-server/bedroom` on the display. Later uploads keep the
   same URL.

Link name rules:

- Start with an ASCII letter or digit.
- Use only letters, digits, `_` and `-`.
- At most 64 characters.

A new link has no media until the first upload.

| Access level | Who can open `GET /{name}` |
| --- | --- |
| `public` (default) | Anyone who knows the URL |
| `local` | Clients on loopback, private/LAN, link-local, CGNAT or IPv6 ULA networks |
| `token` | Requests with a valid `?token=` or `X-Access-Token`; an admin session or preemptive Basic Auth from non-browser clients also works |
| `auth` | Admin session or preemptive Basic Auth from non-browser clients; the route never opens a browser password prompt |

Tokens:

- A token is generated when you select the `token` level.
- You can rotate it in the UI or through the API; the old token stops working
  immediately.
- Token URLs are secrets, so keep them out of logs and analytics.

The admin preview endpoint always requires admin credentials. With
`DISABLE_AUTH=true`, `auth`-level links are not served at `/{name}`.

### Versions, playlists and rotation

One URL can serve more than one file:

| URL | What it serves |
| --- | --- |
| `/{name}` | The live file, or the playlist position the rotation clock currently points at |
| `/{name}?v=3` | Archived version 3 (`404` once it falls out of the history) |
| `/{name}?i=0` | The live file, whatever the rotation is doing |
| `/{name}?i=2` | Playlist item with id 2 (`404` after it is removed) |
| `/{name}.jpg`, `/{name}/latest` | Cosmetic aliases for `/{name}` |

- **History is on by default** with `HISTORY_LIMIT=3` versions per link and a
  `HISTORY_MAX_MB=512` budget shared by all links; the oldest archives are
  dropped first. Set `HISTORY_LIMIT=0` to keep the old replace-only behaviour.
- **A rollback is reversible:** the file that was live is archived by the same
  operation, so restoring version 2 creates version 5 rather than losing
  anything.
- **Playlist items have no thumbnails** on purpose: generating a WebP per item
  would multiply upload cost for metadata nobody looks at. The admin panel
  shows one preview per link.
- **Rotation is stateless.** The position is derived from
  `floor(now / interval)`, so two replicas reading the same `data/` directory
  always agree, nothing runs in the background, and the image cannot flicker
  between two requests inside the same interval. The interval is 5–86400
  seconds (default 60).

### Publishing from scripts

```bash
# Create the link and push its first file in one request.
curl -X POST https://your-server/api/upload \
  -H "X-Api-Key: $PUBLISH_KEY" \
  -F linkName=frame -F autoCreate=1 -F accessLevel=public \
  -F file=@photo.jpg

# Replace the content of an existing link; the previous file is archived.
curl -X POST https://your-server/api/upload \
  -H "X-Api-Key: $PUBLISH_KEY" -F linkName=frame -F file=@photo.jpg

# Add a second file behind the same URL instead of replacing it.
curl -X POST https://your-server/api/upload \
  -H "X-Api-Key: $PUBLISH_KEY" -F linkName=frame -F mode=append -F file=@second.jpg
```

`Authorization: Bearer <key>` works as well. A key authorizes **only**
`POST /api/upload` and `POST /api/link`; everything else still needs the admin
login, so a leaked publish key cannot read the library, change access levels or
delete anything. Keys come from the `PUBLISH_KEYS` environment variable only
(comma-separated, at least 16 characters, at most 32 keys) and are kept as
SHA-256 digests in memory — they never reach `config.json`. Wrong keys share
the brute-force budget with admin logins, so guessing is locked out per client.

A publish key can **add** media but never **replace** it. `POST /api/upload`
with a key creates a new link and uploads its first file, or appends a playlist
item with `mode=append`. A key that asks for the default `mode=replace` on a
link that already has media gets `403 Publish keys cannot replace existing
media`. Replacing a live file is an admin action, so a leaked key cannot deface
links that are already in use.

**Behind a reverse proxy**, set `TRUSTED_PROXY` to *only* the address the
proxy reaches Lanpaper from — one IP or CIDR, or a comma-separated list when
the proxy arrives through more than one hop (a Docker container, for example,
sees the bridge gateway and not the proxy's LAN address:
`TRUSTED_PROXY="192.168.20.1,172.24.0.1"`). Configure the proxy to
**append to or overwrite** `X-Forwarded-For`, and **overwrite**
`X-Forwarded-Proto` and `X-Forwarded-Host`, and to preserve the original `Host`.
Lanpaper reads only the rightmost `X-Forwarded-For` entry from the trusted
proxy and never reads `X-Real-IP`. Without this:

- every visitor appears to come from the proxy's (often private) address, so
  `local` links become reachable for everyone;
- every visitor shares one rate-limit and login-lockout bucket.

A proxy that terminates TLS but forwards no `X-Forwarded-Proto` is the one
exception: the browser's `https` origin then meets a plain-HTTP connection, and
only a request the browser itself marks as same-origin (`Sec-Fetch-Site:
same-origin`) whose host and port fit the other scheme is accepted — the
classic case of a panel behind a small TLS terminator that adds no headers.
Forwarding the header keeps the scheme check exact for every client, including
older browsers that send no `Sec-Fetch-Site`.

See the nginx and Caddy examples in [SECURITY.md](SECURITY.md#reverse-proxy-examples).

## Configuration

Settings are read in this order: built-in defaults, then an optional
`config.json` in the working directory (field names:
[config.example.json](config.example.json)), then environment variables,
which have the highest priority.

- Changes require a restart.
- Invalid numbers or booleans are logged and ignored.
- Out-of-range values fall back to the default.

| Environment variable | Default | Notes |
| --- | --- | --- |
| `PORT` | `8080` | Listening port |
| `ADMIN_USER` | unset | Required unless authentication is explicitly disabled. |
| `ADMIN_PASSWORD_HASH` | unset | The Argon2id administrator credential. Generate with `printf '%s' 'password' \| ./lanpaper hash-password`. Quote the resulting `$...` value in shells/Compose. |
| `DISABLE_AUTH` | `false` | Explicit opt-out for an external auth proxy. Dangerous if misused. |
| `MAX_UPLOAD_MB` | `50` | Per file, 1–512 MiB |
| `MAX_IMAGES` | `0` | `0` = unlimited. Otherwise the oldest non-pinned media is pruned. |
| `HISTORY_LIMIT` | `3` | Archived versions kept per link, 0–50. `0` disables version history. |
| `HISTORY_MAX_MB` | `512` | Global budget for archives in MiB; the oldest are dropped first. `0` disables the budget. |
| `PLAYLIST_MAX` | `8` | Extra files one link can serve from the same URL, 1–64. |
| `MAX_CONCURRENT_UPLOADS` | `2` | 1–8 |
| `MAX_WALK_DEPTH` | `3` | Gallery directory depth, 1–10 |
| `EXTERNAL_IMAGE_DIR` | `external/images` | Server-side gallery. Mount it read-only if possible. |
| `RATE_PUBLIC_PER_MIN` | `120` | Public link requests per client per minute (`0` disables) |
| `RATE_UPLOAD_PER_MIN` | `20` | Uploads and preview regenerations per client per minute (`0` disables) |
| `RATE_BURST` | `10` | Extra requests allowed per window |
| `CORS_ORIGINS` | unset | Comma-separated browser origins allowed to read public media; `*` allows any origin |
| `ALLOWED_HOSTS` | unset | Comma-separated `Host` values the server answers (`example.com`, `example.com:8080`). Unset allows every host; set it to the public name to close DNS rebinding against `local` links. Invalid entries are dropped with a warning. |
| `ALLOW_EMBED` | `false` | Lets other sites frame public media: drops `X-Frame-Options` and the CSP `sandbox` for `/{name}` only |
| `PUBLISH_KEYS` | unset | Comma-separated API keys (16+ characters, max 32) that may create links and add media (`mode=append` or a new link), never replace an existing link's file. Environment only — never written to `config.json` |
| `COMPRESSION_QUALITY` | `85` | JPEG/WebP quality, 1–100 |
| `COMPRESSION_SCALE` | `100` | Stored image size as a percentage of the original, 1–100 |
| `TRUSTED_PROXY` | unset | Address the reverse proxy connects from: an IP or CIDR, or a comma-separated list of them when there is more than one hop. Forwarded headers are trusted only from these. |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | unset | Serve HTTPS from the process itself (TLS 1.2+). Both or neither: a half-configured certificate is a startup error, not a silent downgrade to plaintext. |
| `PROXY_TYPE` | `http` | Outbound proxy type: `http`, `https` or `socks5` |
| `PROXY_HOST`, `PROXY_PORT` | unset | Optional outbound proxy for URL downloads; the way to fetch from a CDN that is blocked for the server's own network |
| `PROXY_USERNAME`, `PROXY_PASSWORD` | unset | Proxy credentials (aliases: `PROXY_USER`, `PROXY_PASS`) |
| `METRICS_ENABLED` | `false` | Enables the authenticated `/metrics` Prometheus endpoint. |
| `REMOTE_INSECURE_SKIP_VERIFY` | `false` | Skips downloaded-media TLS verification. Development only. |
| `PROXY_INSECURE_SKIP_VERIFY` | `false` | Skips HTTPS-proxy TLS verification. Development only. |

A `.env` file in the working directory is loaded as well. Variables that are
already set in the environment take precedence over it.

### Image formats and compression

- **Lossless mode.** With `COMPRESSION_QUALITY=100` **and**
  `COMPRESSION_SCALE=100`, images are fully decoded to validate them, and then
  their original bytes are stored unchanged. This keeps the format (including
  BMP/TIFF) and GIF animation.
- **PNG at `COMPRESSION_SCALE=100`.** PNG stores pixels without loss, so the
  compression pass could only repack identical data: the upload is stored as it
  is, after the same full decode (validation) and with the same thumbnail. On a
  12 MP PNG that is about 1.3 s of CPU instead of 3.2 s. The stored file keeps
  whatever the upload carried, as in lossless mode. A scale below 100 is a real
  transformation, so those uploads are re-encoded, with the fast encoder
  setting: about 10% larger files instead of a slower encode and a 92 MB spike
  in heap use (measured on a 12 MP 16-bit source).
- **Other settings.** The server decodes, scales by `COMPRESSION_SCALE` and
  re-encodes. BMP/TIFF become JPEG, and a re-encoded GIF keeps only its first
  frame. MP4/WebM are stored as they are.
- **AVIF.** Static SDR AVIF is accepted from files, URLs without extensions
  (including image-CDN URLs), and the gallery. In lossless/original mode its
  bytes are kept; otherwise it becomes WebP at the configured quality and scale.
  Previews are always WebP. Lossy AVIF-to-WebP conversion can introduce additional
  loss and is **not guaranteed to reduce size**. Original AVIF public links
  require AVIF support on the receiving device.
  The sandbox is compiled only on first AVIF use, without CGO/system libraries.
  To stay within the existing memory budget, AVIF input is limited to 32 MiB,
  output to 16,777,216 pixels at 8-bit or 8,388,608 at 10/12-bit. Decode execution
  is limited to 30 seconds; memory-heavy streams can fail below those limits.
  Rotation, mirroring and transparency are supported. Animation, HDR,
  wide-gamut/ICC profiles and clean-aperture crops are rejected explicitly,
  including in original mode, rather than producing a misleading preview.
  HEIC/HEIF remain unsupported. See [the decoder policy](internal/avifcodec/README.md).
- **Browser pre-processing.** To reduce upload size, the admin panel
  re-encodes **JPEGs** at the configured quality before uploading them:
  - It never resizes; scaling is always done by the server, the same way for
    file, URL and gallery uploads.
  - It sends the original instead when that is smaller.
  - It is skipped in lossless mode, when the settings can't be loaded, and
    for images above about 16.7 MP.
- **Unsupported and limits.** Animated WebP is not supported; static WebP is.
  Images are limited to 16,384 px per side, 36 M pixels per image and 48 M
  decoded pixels in flight. The images decode in two layouts depending on the
  file: 8-bit sources take 4 bytes per pixel, 16-bit ones 8, so a second cap
  keeps the decodes running at once within 288 MB — the largest allowed non-AVIF image
  still fits on its own, and an upload that would not is answered with the same
  429 "retry shortly" the pixel budget uses. Large or malformed media may be
  rejected even below `MAX_UPLOAD_MB`.

### Remote URLs

- Only HTTP(S) URLs whose every DNS answer is a public address are allowed.
  Private, loopback, link-local, CGNAT, NAT64, 6to4 and Teredo ranges are
  blocked.
- The address needs no file extension: the type is detected from the content, so
  image-CDN addresses such as `https://images.unsplash.com/photo-…?w=1336`
  work as they are. The panel says as much — it never refuses an address for
  lacking an extension — and it tells the two failures apart when the download
  fails: *the server could not reach the address* (DNS, timeout, TLS or a host
  blocked for the server's own network, answered with `502`) is not the same as
  *the address answered with something that is not media* (`400`). The first
  means there is nothing to fix in the link; a server in a country that blocks
  the CDN needs the proxy below or an address it can reach.
- A URL pasted as `<…>`, in «quotes», as a markdown link `[label](url)`, with
  a stray non-breaking or zero-width character, or with the HTML escape `&amp;`
  between query parameters is normalized before the request. The escape
  matters: imgix-based CDNs ignore parameters they do not recognize, so
  `?q=80&amp;w=1336` would silently deliver the full-size original instead of
  the resized file.
- **The server's own limits apply to what it downloads**, and each of them
  answers with its own message: `MAX_UPLOAD_MB` (`413`; 50 MB by default, so a
  link to a 60 MB file is refused), 36 MP and 16,384 px per side (`400 Image
  dimensions too large` — a 48 MP camera photo needs scaling first), and the
  90-second download budget, which is about 570 KiB/s for a 50 MB file
  (`502` when it runs out). The address itself is capped at 2048 bytes, which
  long signed CDN URLs can exceed (`400 URL too long`).
- Addresses the server will not fetch say so (`400 Address is not allowed`):
  credentials in the URL, anything in the private, loopback, CGNAT or
  special-purpose ranges, and metadata hostnames. A picture that lives on the
  LAN itself therefore goes through the gallery (`EXTERNAL_IMAGE_DIR`) rather
  than a URL. A host in another script is converted to punycode by the panel —
  `https://пример.рф/фото.jpg` goes out as `https://xn--e1afmkfd.xn--p1ai/фото.jpg`
  and the field shows that form — because the server passes the host to DNS as
  written and would answer `502`. `POST /api/upload` does not convert: an API
  client has to send the `xn--…` form itself.
- A replacing download briefly needs twice its size on disk (the downloaded
  temp file plus the stored file) and archives the previous file into the
  version history, so a small volume can fill up on repeated replacements.
- The vetted IP is pinned for the connection, even through a configured
  proxy, and each redirect is checked again (at most 5).
- Downloads are streamed to bounded temporary files.
- A JPEG, WebP or TIFF whose EXIF says the picture needs turning (`Orientation`
  3, 6, 8 — what a phone writes for a portrait shot) is turned while it is
  stored, in the stored file and in the thumbnail alike. The compression pass
  drops EXIF, so without that the turn was lost and the photo was served on its
  side.
- A configured **HTTP proxy must route by the IP in the absolute request
  URI**, not by the `Host` header.
- Gallery paths never leave `EXTERNAL_IMAGE_DIR`.

## API

Admin API endpoints accept the sign-in session cookie or HTTP Basic Auth from
non-browser scripts. Browser requests use sessions only. The `/admin` page
accepts only the session cookie so signing out cannot be
undone by credentials retained in the browser's Basic-auth cache. A
`PUBLISH_KEYS` API key also works for the two publishing routes (`POST /api/upload`, `POST /api/link`). The full reference,
with request and response formats, is in [docs/API.md](docs/API.md).

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/wallpapers` | List links (optional filters, sorting, pagination) |
| `POST` | `/api/link` | Create a link: `{"linkName":"bedroom"}` |
| `PATCH` | `/api/link/{name}` | Rename, set `category` / `accessLevel`, `rotateToken`, `rotate` or `removeItem` |
| `DELETE` | `/api/link/{name}` | Delete a link, its media, its archive and its playlist |
| `POST` | `/api/link/{name}/pin` | Toggle pin |
| `GET` | `/api/link/{name}/history` | List archived versions plus the live one |
| `POST` | `/api/link/{name}/rollback` | Restore a version: `{"version":2}` |
| `DELETE` | `/api/link/{name}/history/{version}` | Drop one archived version and free its space |
| `POST` | `/api/upload` | Multipart `linkName` plus `file` or `url`, optional `mode=append` and `autoCreate=1` |
| `GET` | `/api/preview/{name}` | Admin thumbnail |
| `GET` | `/api/external-images` | List gallery files |
| `GET` | `/api/external-image-preview?path=…` | Fetch one gallery file |
| `GET` | `/api/compression-config` | Current compression settings |
| `POST` | `/api/regenerate-previews` | Rebuild thumbnails |
| `GET` | `/health`, `/health/ready` | Public liveness and readiness checks |
| `GET` | `/{name}` | The link's media, subject to its access level. `?v=N` picks an archived version, `?i=N` a playlist item, and `.jpg`/`/latest` suffixes are aliases |

```sh
curl -u admin:"$ADMIN_PASSWORD" -F linkName=bedroom -F file=@photo.jpg http://localhost:8080/api/upload
curl -u admin:"$ADMIN_PASSWORD" -X PATCH -H 'Content-Type: application/json' \
  -d '{"accessLevel":"token"}' http://localhost:8080/api/link/bedroom
curl -u admin:"$ADMIN_PASSWORD" http://localhost:8080/api/link/bedroom/history
curl -u admin:"$ADMIN_PASSWORD" -X POST -H 'Content-Type: application/json' \
  -d '{"version":2}' http://localhost:8080/api/link/bedroom/rollback
curl -H "X-Api-Key: $PUBLISH_KEY" -F linkName=frame -F autoCreate=1 -F file=@photo.jpg \
  http://localhost:8080/api/upload
```

## Production deployment

[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) is the operational guide: topology
(reverse proxy vs. built-in TLS), a configuration checklist, Docker and a
hardened systemd unit, which log lines deserve an alert, capacity planning,
backups, and a pre-launch checklist.

The short version: terminate TLS at a reverse proxy and set `TRUSTED_PROXY` to
the address it reaches Lanpaper from (a list, if there is more than one hop),
keep `data/` on a volume that is actually backed up (`lanpaper backup`
snapshots the database online without stopping the server), use a long
random admin password, set `HISTORY_MAX_MB` to what the volume can spare, and
read every `Warning:` the process prints at startup.

Two properties worth knowing before sizing a host:

- **Authentication uses sign-in sessions.** The browser signs in once through
  the form and keeps an HttpOnly cookie for 14 days. Sessions are stored as
  SHA-256 digests in the `sessions` table of `data/wallpapers.db` (owner-only
  file), so they survive a restart.
  Settings → Account → Sign out ends the current session at once; “Sign out on
  all devices” durably revokes every browser session. Scripts can still send
  the admin password as HTTP Basic Auth on each API request. Either way, TLS in front
  (or `TLS_CERT_FILE`/`TLS_KEY_FILE`) keeps the password private. Failed logins
  are counted per client and locked out for a while. An optional second factor
  (TOTP, enabled in Settings → Account) applies to the sign-in form; wrong
  codes share the same lockout budget as wrong passwords.
- **Image work is bounded.** One image may hold 36 M pixels and at most 48 M
  decoded pixels may be in flight, so a burst of uploads queues instead of
  growing the process without limit. A 36 M pixel upload peaks at about 174 MB
  of memory with the pure Go WebP encoder.

## Metadata storage

Link metadata lives in `data/wallpapers.db` (SQLite, WAL mode). Each change is
one transaction that writes only the changed link. An existing installation that
still has `data/wallpapers.json` is imported automatically on first start; the
original file and a verified backup are kept. The manual staged command, with
dry runs, backups, resumable batches and rollback, is described in the
[migration runbook](docs/SQLITE_MIGRATION.md).

A running server holds `data/.lanpaper.lock`. A second server, `migrate-sqlite`
(outside dry runs) or `recovery repair --apply` on the same `data/` directory
refuses to start until the first one stops.

## Storage scale

Metadata is kept in memory for reads and written to SQLite one changed link at a
time. A single change in a 3,000-link library takes about 2 ms against about
12–21 ms with the former full-file JSON rewrite (timings vary between runs). The full library is still held in
memory, so memory use grows with the number of links. Raw results and methodology
are in [docs/STORAGE_SCALE_BENCHMARK.md](docs/STORAGE_SCALE_BENCHMARK.md).
## Backups and upgrades

Back up the whole persistent `data/` directory: `wallpapers.db` (with its `-wal`
and `-shm` files, or from a stopped server), `media/`,
`previews/` and, if you use them, `history/` (archived versions) and `items/`
(playlist files). Skipping the last two loses only the extra copies: the live
media of every link stays in `media/`.

The browser's **link-list export** is not a media backup:

- It contains link names, non-secret metadata and UI preferences. Access
  tokens are never exported or restored; imported token links get fresh tokens.
- Import validates every record before mutation, creates missing links in
  bounded batches, and never replaces existing links or media.
- The progress notification can cancel between batches. A per-record JSON
  report is downloaded after the operation.

**Upgrading from 0.11.x:**

- Existing data keeps working: `history/` and `items/` are created on demand
  and every new metadata field is optional, so a link that uses
  neither feature is stored exactly as before.
- Version history is on by default (`HISTORY_LIMIT=3`, 512 MB budget). Set
  `HISTORY_LIMIT=0` if you want the previous replace-only behaviour and no
  extra disk use.
- Downgrading after using these features leaves `history/` and `items/` on
  disk; older versions ignore them, so delete the directories to reclaim space.

**Upgrading from 0.9.x:**

- Existing data keeps working.
- The Docker image still runs as uid 100 / gid 101, now pinned explicitly.
- Building from source needs Go 1.26+.

**Very old installations** stored media in `static/images/`. At startup it is
moved to `data/media/` and `data/previews/`.

- If that media was on a separate volume, mount it at `static/images/` for the
  first start, then back up the new `data/` directory.
- Old static URLs stay blocked, so they cannot bypass link access rules.
- Corrupt metadata stops startup instead of being silently wiped.

See [CHANGELOG.md](CHANGELOG.md) for release notes and [ROADMAP.md](ROADMAP.md)
for planned work.

## Development

```sh
gofmt -l .                  # must print nothing
go vet ./...
go test -race ./...
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
node --test tests/*.test.cjs # API surface, UI contracts and i18n parity
go test -run='^$' -fuzz=FuzzRouteSelectors -fuzztime=30s ./handlers # or any Fuzz* target; CI runs them all
docker build -t lanpaper .
```

CI runs the same checks on Go `oldstable` and `stable`. It then builds the
Docker image, smoke-tests it, and publishes `linux/amd64` and `linux/arm64`
images from `main`. Pushing a version tag runs the same gate and creates the
GitHub release (see `.github/workflows/release.yml`).

Contributing — invariants, compatibility rules and review bar:
[CONTRIBUTING.md](CONTRIBUTING.md).

## Licensing and commercial use

Lanpaper is **MIT licensed** ([LICENSE](LICENSE)): you may use it, modify it,
redistribute it and sell it, including as a paid hosted service, as long as the
copyright notice and the licence text travel with your copies. It comes without
warranty, and no trademark rights are granted.

Every dependency is permissive too — BSD-3-Clause, MIT, and SIL OFL 1.1 for the
bundled font — and nothing copyleft is linked into the binary or served by
it, so a commercial offering carries no source-disclosure obligation. The
component list, with the licence texts a redistribution has to reproduce, is in
[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). Every first-party source file
carries an `SPDX-License-Identifier: MIT` header, so licence scanning tools can
verify this mechanically.

Planning a proprietary or open-core licence later? Set up a CLA (or copyright
assignment) **before** accepting outside contributions: MIT-inbound code cannot
be relicensed unilaterally.

Security reports: see [SECURITY.md](SECURITY.md). Deployment and operations:
see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).
