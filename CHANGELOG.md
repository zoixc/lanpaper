# Changelog

Notable changes to Lanpaper. Docker images are published as
`ptabi/lanpaper:<version>` and `ptabi/lanpaper:latest`.

## [Unreleased]

### Added

- **Optional two-factor sign-in (TOTP).** Settings → Account enrols an
  RFC 6238 code from any authenticator app (six digits, 30-second step,
  ±1 step window). Enrolment and disabling both require a current code,
  the secret lives in the mode-0600 database, and the sign-in form asks
  for the code only after enrolment — wrong codes share the login
  lockout. HTTP Basic scripts stay single-factor because they cannot
  enter a code interactively.
- **`ALLOWED_HOSTS` / `allowedHosts`.** An optional Host allowlist that
  refuses unknown names with `400` before routing, closing DNS rebinding
  against `local` links (the trusted proxy's `X-Forwarded-Host` counts).
  Unset — the default — allows every host, exactly as before.
- **Audit events** for destructive admin actions: `link_deleted`,
  `link_renamed`, `link_access_changed`, `link_token_rotated`,
  `history_rollback`, `totp_enabled`/`totp_disabled` and two-factor
  `auth_failure`/`auth_lockout`, each carrying the client address from
  the same trusted-proxy rules as rate limiting.
- **`lanpaper backup`** snapshots the metadata database while the server
  runs: SQLite `VACUUM INTO` into one self-contained file at a single
  commit, written mode `0600`, destination must not exist. Covers
  `data/wallpapers.db` only; pair it with a copy of the media tree (the
  disaster-recovery runbook shows both procedures).
- **Metric counters for alerting:** `lanpaper_auth_failures_total` by
  fixed stage (`password`/`totp`/`publish`/`other` — caller input can
  never become a label), `lanpaper_auth_lockouts_total` and
  `lanpaper_unknown_host_rejections_total`, so the documented log alerts
  can also come from Prometheus.
- **CI fuzzing.** Every `Fuzz*` target runs for 30 seconds on each push
  and pull request (a new `fuzz` job; the existing jobs keep their
  `needs:`). The fuzz job shares the pinned action SHAs of the other
  jobs, `govulncheck` is current at v1.11.0 (not a Dependabot-managed
  action), and Dependabot now watches the Playwright stack in
  `tests/e2e` as well.
- **E2E coverage for the second factor.** A browser test enrols TOTP
  through the settings UI, mints the RFC 6238 codes itself from the
  shown secret, verifies the sign-in gate (code required, wrong code
  rejected, current code accepted) and disables the factor again — with
  a safety net that restores the shared server for the other specs.

### Changed

- Session cookies carry the `__Host-` prefix over HTTPS (`Path=/`, no
  `Domain`, `Secure`), so a sibling service on the same host cannot
  shadow them. Existing cookies keep working and are replaced at the
  next sign-in; sign-out clears both names. Plain HTTP is unchanged.

### Removed

- **Plaintext `ADMIN_PASS` / JSON `adminPass`** and the
  **`INSECURE_SKIP_VERIFY`** alias. Migrate with
  `printf '%s' 'password' | ./lanpaper hash-password` into
  `ADMIN_PASSWORD_HASH`, and replace the alias with
  `REMOTE_INSECURE_SKIP_VERIFY` / `PROXY_INSECURE_SKIP_VERIFY`.

## [0.21.0] – 2026-10-16

### Added

- Static SDR AVIF input from files, public HTTP(S) URLs without extensions and
  the server gallery. Original mode keeps the source; compressed mode converts
  to WebP. Thumbnails and regeneration work in both modes, with alpha and
  primary-item orientation preserved.
- A lazy, pinned libavif/dav1d WASM decoder with hard memory and execution limits,
  caller cancellation, and reservations in the existing shared memory/pixel
  budgets. Existing image decoders are unchanged. AVIF has tighter resource
  limits documented in the README; unsupported animation/HDR/colour profiles
  and clean-aperture crops are explicitly rejected even in original mode.
- AVIF regression tests for complete uploads, URL sniffing, gallery, scaling,
  playlists, original-byte retention, regeneration, transparency, corruption,
  budgets, cancellation, WASM limits and container-parser fuzzing.

### Fixed

- **A photo whose EXIF orientation asks for a turn is no longer stored and
  served sideways.** That tag is what makes a portrait shot from a phone
  portrait: the pixels come off the sensor landscape, and every viewer is asked
  for a quarter turn. Nothing in Lanpaper read it, and the compression pass
  re-encodes the picture — dropping EXIF on purpose, since it also carries the
  location — so the turn was gone for good: the link, the panel thumbnail and
  the display all showed the same photo on its side, while every other viewer
  showed it upright. The tag is now read before the decode (JPEG, WebP and TIFF;
  a value outside the eight defined ones is ignored) and baked into the pixels
  of the stored image and of the thumbnail. Lossless and original mode keep the
  bytes, and with them the tag, exactly as before — only the thumbnail is turned
  there, because it never carried a tag of its own — and rebuilding previews
  applies the same turn. Measured cost on a 12 MP JPEG: ~106 ms and one image's
  worth of memory, against ~490 ms for a per-pixel copy through the `image.Image`
  interface. AVIF is unchanged: its `irot`/`imir` are applied by the decoder.
- A host written in another script is converted to punycode by the panel before
  the address is sent, so `https://пример.рф/фото.jpg` is fetched instead of
  answering `502`: the browser's URL parser is the only party here that can do
  the conversion, and the server passes the host to DNS as it is written. The
  field shows the address that will really be requested. Credentials, other
  schemes and anything that does not parse stay as typed — those are refused
  with their own message. `STATIC_CACHE` bumped.
- Canceled first-use AVIF requests return promptly while one bounded shared
  initialization finishes. Runtime failures return 503 instead of 400.
- Upload replacement history uses the service's injected store rather than
  silently updating the global store.
- Clean installations no longer log a failed legacy migration for `.gitkeep`
  placeholders.
- Removed a systemd setting incompatible with AVIF's JIT; corrected the metrics
  endpoint and soft-memory-limit deployment guidance.
- Version history now also archives the previous live file when a replacement
  changes the stored extension (including original AVIF to compressed WebP).
- **Adding media by URL no longer refuses an address that carries no media
  extension.** The panel's dialog tested the pasted address against a
  `\.(jpg|png|…)$` pattern before sending it, so every image-CDN link —
  `https://images.unsplash.com/photo-…?w=1336`, the shape Unsplash, imgix and
  most resizing CDNs serve their files under — was refused in the dialog with
  "No image or video at this address" and the submit button stayed disabled.
  The server had accepted those addresses since content sniffing replaced the
  extension, and the panel's own hint text followed the extension. The check now
  validates only what the server would reject anyway (scheme and length) and
  describes what will happen: a known media extension is confirmed, everything
  else is handed to the server, which decides by content.
- The dialog names the two download failures apart. An address the server cannot
  reach at all — DNS, a timeout, TLS, a CDN blocked for the server's own country
  — answers `502` and reads "the server could not connect to this address",
  while an address that answered with something other than media keeps `400`.
  Before, every failure said "No image or video at this address", which sends
  someone hunting for a fault in a link that is fine.
- `&amp;` in a pasted address becomes the query separator it stands for, in the
  panel and in `POST /api/upload` alike. Copied out of a page source or a
  markdown file, a link reached an imgix-based CDN with parameters named
  `amp;w`, which the CDN ignores: the answer was the full-size original — a
  different and much larger file than the resized one the user picked.
- **Every limit on a URL upload and every failure of one now has its own
  answer**, so a refusal names something the user can act on. The gates were
  audited end to end (`handlers/url_matrix_test.go` holds the inventory) and
  four of them were saying the wrong thing:
  - A download over `MAX_UPLOAD_MB` answered `400 Failed to load media` — the
    same answer as "your link is wrong", although the address and the file are
    fine. It is `413 File too large` now, as for a local file, and it is
    enforced twice: on `Content-Length` and again while the body is streamed,
    so a chunked answer that declares no length cannot slip past.
  - An unwritable or full media directory answered as a download failure. The
    address was fetched successfully; what failed was the write. It is
    `500 Failed to save media`, with the real cause (`ENOSPC`, `EACCES`,
    `EROFS` — told apart from a connection that died mid-transfer) in the log.
  - An address the SSRF rules refuse — private, loopback, CGNAT, a metadata
    hostname, credentials in the URL — answered the same `400 Failed to load
    media` as a `404` at the CDN. It is `400 Address is not allowed`, and the
    panel says what to do instead: the server gallery.
  - A picture over the dimension limits (36 MP, 16,384 px per side) was reported
    as `Invalid image or dimensions too large`, indistinguishable from a
    truncated file, though the fixes are opposite: scale it down, or fetch it
    again. The two are separate answers (`400 Image dimensions too large` and
    `400 Invalid image`) and two separate panel messages.
- In the panel: a `429` from the upload rate limit or the concurrent-download
  ceiling reads "the server is busy, try again shortly" instead of quoting the
  server's English log line; pasted addresses lose the quotes, brackets and
  invisible characters (zero-width space, soft hyphen, BOM) that chat clients,
  prose and PDFs add — the non-breaking space stays, because it is a real space
  and now says so (`url_malformed`); and the 2048-byte length check counts bytes
  as the server does, so a Cyrillic address no longer passes here and fails
  there. `STATIC_CACHE` bumped.

- **The header action buttons are outlined now, so they stop dissolving into the
  gradient.** Select-multiple, theme and settings drew their glyph straight on
  the canvas — no fill, no border — and over the library gradient what the user
  saw was a bare icon whose edges depended on whatever the field was doing under
  it; on the dark side the view switch did not cover for them either, because its
  chosen tile is `--surface`, darker than the plate it sits on, so the picked
  view read as a hole. The row now carries the same plate the rest of the panel
  already uses for hover — `--surface-hover` — and what makes the button visible
  is a single hairline: half of `--border-2` mixed into the plate's own fill in
  light themes, white at 8 % in dark ones. Deliberately dimmer than a plain
  border: at full `--border-2` the row read as a frame drawn around each button,
  which is exactly what it was supposed to stop looking like. The fill is
  deliberately almost the same as the field (3–4 levels of 255 where it was 0
  before), so the row stays as quiet as it was, and the outline is what answers.
  Hover darkens the glyph and moves the edge to `--border-strong`; the pressed
  state paints the edge and the glyph with the accent; the chosen view keeps its
  sliding `--surface` tile, sitting exactly on the button box — its 2 px offset
  is the group's own padding, which that tile is measured from, so at 3 px it lay
  a pixel low and a pixel right of the glyph — and the view switch keeps its
  32 px height with the border folded into its padding.
  Seven contrast pairs cover the plate, its resting and accent glyphs, its edge
  (against the plate and against the field) and the tile on top of it, for all
  six palettes in both themes, and the edge weight the CSS and the checker share
  is asserted against it in `tests/frontend-contract.test.cjs`. `STATIC_CACHE`
  bumped.

- **Clicking the search row no longer draws a frame around the field.** The
  panel shows focus for the keyboard only, through the global `:focus-visible`
  rule — but Chrome treats a text input as keyboard-focused even when the click
  came from the mouse, so every click left a rectangular outline inside the
  rounded row, at odds with the field's own fill-and-border focus. The shell now
  records what the last input was (`data-input` on the root element), and the
  outline is dropped after a pointer only; a keyboard focus keeps the ring it
  had.

- **The library background is one field again, not a rectangle cut off by the
  rail and the header.** The wash lived in `.content` — a radial glow inside the
  content box, which starts below the header and to the right of the rail — so it
  ended in a straight line along both edges. It is a full-window layer now
  (`.canvas-wash`, fixed, under everything), which the two bars then have to
  respect: the rail is a column beside the content, nothing scrolls under it, and
  it carries no fill at all (deviation under it: 0 levels), while the header must
  stay opaque because cards scroll under it, so it paints the same field itself
  from one shared value (`--studio-canvas-field`) with the background anchored to
  the viewport — deviation inside the header: 0.1 levels on average, 2 at worst,
  which is dithering. No backdrop blur and no `color-mix` film is left on either
  bar: a translucent film dims the field on one side of the edge, which is the
  same "cut off" reading in reverse. The field stays still while the library
  scrolls and follows the palette in both themes; `prefers-contrast` and forced
  colours drop it and make both bars opaque. The contract test pins the
  arrangement. `STATIC_CACHE` bumped.

### Changed

- **The loading screen no longer draws a copy of the panel.** The first version
  did: a rail holding the brand, an action row, a label and four filter chips, a
  header line, a search row and a dot row. A drawn copy ages with every design
  change, and this one had: the grid stood 26px above the real one, the phone's
  rail band was 60px against a real 114px, and it drew four chips where the rail
  had eight. What the screen shows now is assembled from what the panel is
  assembled from — the rail's width, the head row and the content paddings are
  tokens the panel's own rules read, and the tiles are the panel's `.grid`,
  `.card` and `.card__frame` plus a caption space the height of the real one, so
  the columns, the 16:9 frame, the list row (all three thumbnail steps) and the
  card's plate come from the rules that draw the actual cards. `prepaint.js`
  hands over the saved view with the panel's own `grid--list` class, so a saved
  list opens as a list, and nothing in the boot rules is a pixel size of its
  own. Measured against the live panel at 1440px: rail, grid origin, tile box
  and frame identical in both views; the 26px that used to be wrong are gone.
  The panel's padding declarations moved into `--studio-pad-top/inline/bottom`,
  `--studio-rail-pad` and `--card-body` for the shared reading, which also folds
  the desktop rail's `padding-top: 0` override into one value; on a phone the
  rail band (a filters row) and the head row (a wrapped search) stay
  content-sized, so the tiles there stand 77px above the real grid — a number
  invented for them is exactly what drifted before. The contract fails if the
  boot rules carry a pixel size of their own again. `STATIC_CACHE` bumped to
  `lanpaper-static-v42`.

- Replaced the library canvas registration-mark pattern with a subtle, static,
  palette-aware gradient in both light and dark themes.
- Removed unreachable library handlers, redundant decoding/rate-limit paths,
  production-only test scaffolding and the unused dark-logo asset.
- Third-party notices now include the embedded AVIF module and wazero, missing
  Go dependencies and Manrope, with verbatim redistribution licenses.

## [0.20.0] – 2026-10-14

### Fixed

- The typeface is no longer downloaded twice. The panel preloaded
  `/static/fonts/manrope-latin-wght-normal.woff2` with a `?v=` hash that the
  stylesheet never adds to its own request, so the two were different URLs:
  the preloaded copy was never used — the browser warned about it — and the
  font came a second time for the CSS. Fonts in the markup now stay
  unversioned, exactly as the stylesheets ask for them.

### Changed

- The service worker no longer precaches `/static/logo-dark.svg`. Nothing on
  the panel or the sign-in page asks for it: the wordmark is one file,
  recoloured for the dark theme.

- `h()` lost its `html` key, the one place where a string could reach
  `innerHTML`. Nothing passed anything to it — nodes are built from nodes and
  text — and keeping an unused sink is how a name or an address ends up being
  parsed as markup.

- The panel no longer flashes its unassembled markup while it loads. The saved
  markup is not the layout the user gets — `initializeStudio()` moves the header
  into the navigation rail, `hydrateIcons()` draws the icons and
  `applyTranslations()` writes the labels — so a boot screen showing that final
  skeleton (rail, header row and a grid of shimmering tiles) now covers the
  panel from the first paint until `app.js` reports it built. `prepaint.js`
  arms it, and it releases itself on a timeout or on a panel script that failed
  to load, so a broken script can never leave the panel permanently blank.
- A Russian panel no longer swaps its typeface after the first paint. The
  markup preloads the Latin subset of Manrope, which covers link names in every
  language but not the labels of a Russian interface, so the brand, the page
  title and the card names were drawn with a fallback and then re-drawn.
  `prepaint.js` now preloads the Cyrillic subset for the language the panel will
  actually use — resolved the way `langFromPrefs()` does it: the saved choice,
  then the browser language.
- The installed app opens in the colour the panel paints. `manifest.json` still
  carried a pre-Studio background (`#f5f6f9`) for `background_color` and
  `theme_color`; both now use the Studio light background (`#fafafa`), which is
  also the only safe choice for the splash screen, because the icon is dark and
  opaque.
- The brand mark no longer melts into a dark rail. It is one bitmap for both
  themes — a dark tile (`#1B1C1E`) carrying a light glyph — and on the dark
  canvas (`#171717`) the tile had 1.06:1 against it, so the mark stopped being
  a tile and read as a floating glyph. It is inverted in the dark theme, the
  same move the sign-in wordmark (`.login-card__logo`) already made: a light
  tile carrying a dark glyph.
- A field the browser filled in keeps the panel's colours. Chrome and Safari
  paint an autofilled input with their own background and ignore
  `background-color`, so a saved username or password arrived pale blue in the
  light theme and blue-grey in the dark one — the one place the panel showed a
  colour it never chose. The fill is now covered with an inset shadow in
  `--surface` (`--surface-2` on the sign-in card) and the text with
  `-webkit-text-fill-color`, the only two layers the browser does not
  overwrite; the focus ring is kept in both.

### Changed

- **UI work can be reviewed by eye before it merges.** `tests/e2e/visual.spec.js`
  shoots the states ROADMAP.md asks for — desktop, tablet and phone, both
  themes, a full and an empty library, the link panel and the settings sheet —
  into `tests/e2e/screenshots/` (gitignored), and CI uploads them as the
  `visual-review` artifact on every run, including failed ones. It seeds the
  saved theme and language, so shots do not depend on the runner's locale or
  colour scheme, and filters the grid to links it created itself, so shots do
  not depend on what other specs left on the shared server. Nothing is asserted
  about pixels: the gate is a person looking at the picture, which is exactly
  what 0.13.0 was missing.
- The video stage in the link panel takes its colour from a `--stage` token
  instead of a literal `#000`, so the letterbox around a fitted video is one
  declared value rather than a colour no palette could reach.
- Removed tokens nothing referenced any more: `--bg-2` (declared per palette and
  per theme), `--warning` and `--warning-soft` (a state the monochrome palettes
  deliberately do not have), `--matte-line`, `--shadow-sm`, `--t-3xl` and
  `--z-sticky`. The structural check already fails on a `var()` reference to an
  undeclared token, so a future use of a removed name cannot pass silently.
- `design/README.md` now says that the app has looked like Studio since 0.19.0
  and that `v2/` and the earlier mockups are history, and points at the
  screenshot gate instead of a manual browser pass.
- The settings and inspector sheet takes its edge shadow from a
  `--studio-sheet-shadow` token instead of a literal `rgb(0 0 0 / 28%)`. Every
  other shadow in the file is declared per theme — a dark theme needs a much
  heavier one (55% where a menu takes 24%) — and a literal cannot follow the
  switch, so the sheet was the only piece of chrome whose shadow stayed the
  same in both themes. The light value is unchanged.
- The theme and settings buttons no longer change place when the rail is
  folded. They used to sit at the bottom of the rail and fly into the appbar
  every time it collapsed — one node cannot be in two places (one id, one
  focus) and a duplicate would break both, so their only home is the appbar,
  or the action row in the rail band on a phone. «Новая ссылка» still moves
  into the appbar when the rail is folded: its home is the rail, and a folded
  rail is removed entirely.
- A contract test fails on a colour literal anywhere except the badges, play
  and select buttons painted on top of a frame, whose backing is dark in both
  themes by design. Anything else that picks a colour of its own is the shade
  that does not follow the switch, so it has to read a token instead.
- **The rail and the appbar share one top line.** The brand block is now
  exactly as tall as the appbar row (`--studio-head-height`, 66px, 56px on a
  phone), so the mark, the name and the «Ссылки» title sit on the same centre
  line instead of three different ones. The brand's bottom margin and the
  grid's top padding are the same 26px, which puts the top edge of «Новая
  ссылка» level with the top edge of the first card. The boot skeleton reads
  the same token, so it keeps standing in for the header it copies.
- Folding the rail now animates. `.studio.sidebar-collapsed` removed it with
  `display: none`, which no transition can run on, so the panel snapped. The
  rail slides out over 260ms instead, and `visibility` is taken away only when
  the movement ends — a folded rail cannot be reached by Tab or read out by a
  screen reader. The content's padding follows the same curve rather than
  jumping to the new width once it is over. The slide respects the system's
  reduced-motion switch like every other movement in the panel.
- **The library canvas carries registration marks instead of dots.** A sparse
  96px grid of rings with a crosshair — the marks a proof sheet carries, and
  the character a monochrome photo library can afford. It is still a drawing
  baked into a data URI (no requests, no filters, no motion), one per theme
  because the colour has to be part of the drawing, and it is dropped when the
  reader asks for more contrast.
- Hovering a card zooms its photograph by 4% instead of 1.5%. At 1.5% a 400px
  card grew by two pixels a side, which read as nothing at all; the frame clips
  the movement (`overflow: hidden`), so the card itself stays the same size.
- **A phone no longer folds its navigation away.** Collapsing sets
  `.sidebar-collapsed`, and that rule removes the rail entirely
  (`display: none`) — not only its width. On a phone the rail is not a sidebar
  but a horizontal band, and it carries the filters, the new-link button and
  the only copy of the theme and settings buttons, so folding it left nothing
  to reach them with. The saved preference is now honoured only where the rail
  is a sidebar, and the toggle is not offered where it cannot be used;
  `prepaint.js` keeps the band up before the first paint, so a rotation or a
  reload cannot flash an empty strip. On a desktop nothing changed.

- **The header no longer reshuffles when the navigation rail opens.** Opening
  the rail takes the width of a column away from the header, and the row was
  allowed to wrap, so the controls could drop to a second line; the compact
  new-link button — one node that moves between the rail and the header, and a
  move in the DOM cannot be animated — vanished at once, and the search jumped
  into the space it left. The button now lives in a slot that is always in the
  header, so it is the slot that opens and closes (width `0` ↔ `32px`, together
  with the gap it carries and its own opacity), and the rest of the row travels
  with it; the button goes back to the rail only after the slot has closed, and
  it keeps its compact form on the way out, so the full caption cannot flash
  inside a narrowing slot. The row stays on one line: when the space runs out
  the search gives way down to a floor of `132px`, and then the title is cut
  short with an ellipsis.
- **Accent details follow the palette.** In the monochrome palette the accent
  *is* the text colour, so a detail painted with `var(--text)` looked right
  there and wrong everywhere else: the focus ring, the underline of a pressed
  chip, the dot and the fill of the active collection and the underline of the
  focused name field stayed neutral grey on every colour palette. They are
  painted with `var(--accent)` now — the same colour in monochrome, and the
  colour the user picked everywhere else.

- **The washes follow the palette.** The search field, the view-toggle group,
  the count next to the title and the active filter are all painted with
  `--surface-hover`, and that token existed in the base `:root` only, with the
  indigo value: every palette that redefines `--surface-2` — sage, clay,
  graphite and ocean — kept the blue-grey wash, in both themes. A palette now
  declares the whole ramp it repaints, and a test fails when one of the five
  washes is left behind.
- **A text field no longer draws a frame on focus.** The caret already shows
  where the typing goes, and a ring turned the search row into a separate
  object on a flat panel: focus is a fill one step deeper now (`--surface-3`,
  `--surface-2` for a bare input, `--surface-hover` for the create/rename
  field) together with the icon gesture the field already had. Buttons, chips,
  switches and selects keep their focus ring — it marks a control you are
  about to press, not a line you are typing.
- **The create dialog no longer hides under the phone keyboard.** Below 520px
  `.dialog` became a full-width bottom sheet, so the keyboard covered it
  together with the field it was opened for. It is centred again on every
  screen — and no longer full width, since it is not glued to the bottom edge
  any more — and it lifts by half of the keyboard height, which the overlay
  controller publishes as `--keyboard-inset`: a virtual keyboard changes the
  visual viewport, not the layout, so a centred dialog would otherwise stay
  put and sink.

- **Shadows and the transparency checker follow the palette too.** All six
  shadows were painted with one hard-coded indigo grey (`rgba(20, 22, 32, …)`)
  in every palette and both themes; every palette now sets `--shadow-rgb` and
  the shadow tokens read it, so a sage panel casts a sage shadow. The
  checkerboard behind a transparent frame had two colours of its own, declared
  in the base only and therefore blue everywhere: it now uses the same two
  surface steps the rest of the panel uses, which is one fewer set of literals
  to keep in sync and one fewer place where a palette can be forgotten.
- **The brand matches the button it stands above.** The mark and the app name
  span the same width as «Новая ссылка», and the mark starts at the left edge
  of that button, so the two left edges line up. The gap between the mark and
  the name is 12px — the same proportion to a 25px mark that the button keeps
  between its 7px gap and 14px icon. The name is set in the size of the page
  title: both read one `--studio-title-size` token (20px, 18px on a phone,
  17px below 340px), and the name keeps its own face and weight. It is not
  clipped with an ellipsis any more: the mark, the gap and «Lanpaper» — 85px
  in 20px Manrope, measured against the shipped font file — need 122px of the
  142px the narrowest rail gives the button, so the word reads in full, and a
  test fails if the row ever stops fitting.
- **«Ссылки» is no longer cut short before the search has given way.** An
  earlier change put the appbar row on one line and let the title shrink with
  an ellipsis, so near the phone breakpoint the word was cut to «Ссы…». The
  title does not shrink at all now — the search narrows to its floor instead,
  which keeps the word whole in every language, including with the «select
  all» chip beside it in selection mode.

## [0.19.1] – 2026-10-13

### Fixed

- Mobile Studio layout keeps the `Lanpaper` brand name visible in the top bar,
  removes coarse-pointer control distortions and button sheet-grip overrides,
  and hides the desktop keyboard-shortcuts reference inside mobile settings.
- Sliding view-mode and segmented control indicators (`grid`/`list`, panel tabs
  and theme selector) align flush with their button icons across desktop and
  mobile viewports.
- First-paint bootstrap (`prepaint.js`, `admin.html`, `login.html`) applies the
  Studio layout classes, collapsed-rail state, `Manrope Studio` font preload and
  palette-aware `theme-color` before initial render, and brings dark-theme wordmark
  and six-language translations (`en`, `ru`, `de`, `es`, `fr`, `it`) to the sign-in
  page.
- Consolidated `static/css/studio.css` by removing dead prototype overrides and
  merging scattered `@font-face` and `:root.studio` blocks; bumped precache to
  `lanpaper-static-v17`.

## [0.19.0] – 2026-10-13

### Fixed

- Settings show the selected palette name immediately, centered beside its
  swatches without a first-selection layout shift.
- Video cards no longer fetch media as images. The link panel loads a native
  player only after activation, uses the authenticated preview endpoint and
  releases media on tab changes and dismissal. Portrait video and native
  controls stay inside the preview frame. Unsupported media gets a clear error.
- The design sandbox uses a static GIF thumbnail and real on-demand video
  fixtures, rather than animated thumbnails or metadata-only video placeholders.

- Libraries larger than 12 links now render icons and load subsequent chunks
  without an undefined `CHUNK` exception. Rendering uses the shared state limit.
- The offline banner lives inside the sticky header instead of covering its
  controls. Dark-theme secondary text and select arrows have stronger contrast;
  neutral hover fills and focus rings are consistent. Conflicting mobile search
  rules were consolidated, preserving the full-width search and scrolling filters.
- CI checks production CSS contrast in all six palettes and both themes, including
  nested surfaces. The old design-check entry point delegates to the same checker.

### Changed

- Release version `0.19.0`: bring the approved Studio layout into the main
  application, with local Manrope fonts, restrained chrome, collapsible navigation,
  stable grid/list media geometry, subtle texture, translated navigation/video
  labels in all six languages and the visible version footer. The sign-in page
  retains its separate presentation.
- Precache Studio's public assets in static cache v16. Authentication, CSP,
  protected-media caching boundaries and the image upload pipeline are unchanged;
  no server video codecs or runtime dependencies are added.

- **Production CSS is easier to edit without changing the design.** Consistent
  formatting, a section map, spacing/component-padding tokens and documented
  layer tokens preserve the existing values and cascade. Animation contracts
  tolerate whitespace changes. Development-only formatting and structural/token
  checks run in CI; `docs/STYLE_GUIDE.md` documents safe edits and cache updates.

- **The sign-in card says "Lanpaper" once, in a readable size.** `logo.svg` is
  the full wordmark — the icon plus the word — but the card drew it inside a
  56x56 box meant for the icon alone, so the word came out a few pixels tall
  while a separate heading repeated the name next to it. The wordmark is now the
  heading of the card, at its own 4:1 ratio: 220x55 on a 360px card, and it
  keeps the level-one heading and the accessible name (`alt="Lanpaper"`).
- **Encoders that cannot change quality now cost less CPU and less memory.**
  Three measured changes, all of them trading a little disk space for a lower
  peak:
  - The stored WebP is encoded at effort 0: on a 12 MP photo, 833 ms of CPU
    instead of 1119 ms (26% less) for 1.5% more bytes. The admin thumbnail keeps
    its own setting, which was already tuned for a 640x360 image.
  - A PNG that is being scaled is encoded with `BestSpeed`: on a 12 MP source
    the default level takes the same time on a 16-bit one (1.83 s vs 1.74 s) or
    20% more on an 8-bit one, and grows the heap by about 92 MB while it runs,
    for 8-10% smaller files. Unscaled PNG uploads keep their bytes and never
    reach this encoder.
  - The shared decode budget now also caps the memory the decoded images will
    actually occupy, not just their pixel count. `image.Decode` allocates four
    bytes per pixel for the usual 8-bit sources but eight for 16-bit ones (a
    12 MP 16-bit PNG is 101 MB of `image.RGBA64`), so the pixel budget alone let
    two 20.9 MP 16-bit PNGs decode together: measured peak RSS grew by 336 MB.
    The byte cap keeps such combinations within 288 MB — the largest image the
    app accepts (36 MP) still fits on its own — and the refused upload gets the
    existing 429 "image processing busy, retry shortly"; preview regeneration
    waits for a free slot, exactly as it already did for the pixel budget.
- **PNG uploads no longer spend two seconds re-encoding identical pixels.**
  With `COMPRESSION_SCALE=100` (the default) and a quality below 100, a PNG used
  to go through the full compression pass: decode, scale by 100% and re-encode
  the same pixels with the stdlib encoder. PNG is lossless, so the result
  differs from the upload only in how the same data is packed, and the Encoder
  is measurably slower than the encoder that produced most PNGs in the first
  place — on a 12 MP PNG the pass costs about 2 s of CPU and, on a file already
  written with a fast encoder, comes out about 8% *smaller*, while PNGs written
  at the default level come out the same size or larger. Those uploads are now
  stored as they are, after the same full decode that rejects malformed files
  and with the same admin thumbnail, which takes the whole upload from 3.2 s of
  CPU to 1.3 s. Scaling below 100 still re-encodes, and GIF keeps its documented
  single-frame re-encode because the palette quantiser is what flattens it.
  Like lossless mode, keeping the bytes keeps any ancillary chunks the upload
  carried (JPEG and WebP are still re-encoded, which keeps dropping their EXIF).

- **Downscaling is an order of magnitude cheaper, so uploads no longer spike
  the CPU.** Fitting the admin preview and scaling a stored image used to run a
  bilinear kernel widened to the scale factor, which calls `At()` — and a
  colour conversion — for every source sample; the kernel support grows as the
  scale shrinks, so a big downscale cost tens of interface calls per
  destination pixel. Measured on a 12 MP photo, the 640x360 preview took about
  470 ms of CPU and halving a 24 MP photo about 1.1 s, several times the JPEG
  decode (176 ms) or the WebP encode next to them. Both now go through a box
  average computed on raw pixel rows (JPEG-encoded sources are reduced plane by
  plane in YCbCr, with no RGB round-trip at all), which touches every source
  pixel exactly once: the same preview costs about 18 ms instead of 470 ms, and
  the 24 MP halving about 73 ms instead of 1.1 s. The whole non-lossless upload
  path therefore drops by roughly 40% of its CPU. The two filters do not
  produce identical pixels — on real photos they differ by a mean of 1.5 levels
  of 255, which the JPEG encoder's rounding then absorbs — and the box average
  is the more faithful of the two, because every source pixel contributes with
  equal weight. Paletted, 16-bit and generic images keep the kernel path, and
  `handlers/downscale_bench_test.go` keeps both measured. End to end (release
  build, 2.6 GHz x86-64), uploading a 12 MP JPEG 4130x3070 and 3.2 MB costs the
  server 0.61 s of CPU instead of 1.10 s: the request is single-threaded, so the
  CPU peak it produces is halved.
- **Preview WebP encoding uses effort 1 instead of 3.** On the preview the two
  presets produce the same bytes (34,830 vs 34,866 for a 12 MP photo), while
  effort 3 takes twice as long: about 105 ms instead of 50 ms per preview.
  Effort 3 only paid off on flat graphics, and those previews were a few
  kilobytes to begin with. A box-filtered thumbnail does keep more detail than
  the wider kernel blur did, so a preview is now roughly 20% larger in bytes
  (about 6 KB on a 640x360 photo) — the encoder's effort setting does not
  change that.
- **A stored JPEG is re-encoded from the YCbCr planes** of the downscaled
  image, so the encoder's own fast path reads them directly. The stored file is
  about 0.2% smaller and measurably no worse than the previous RGBA round-trip.


## [0.17.0] – 2026-10-11

**Upgrade notes — read before deploying**

- **The first start imports `data/wallpapers.json` automatically.** When there is
  no `data/wallpapers.db`, the server checks the JSON checksum, writes a durable
  backup named `data/wallpapers.json.pre-sqlite-<UTC time>.bak`, and imports the
  records. The original JSON file stays on disk and is never written again.
- **Rollback is manual.** Lanpaper 0.17.0 no longer writes `wallpapers.json`, so
  changes made after the upgrade exist only in `data/wallpapers.db`. Returning to
  an earlier release means restoring the pre-upgrade JSON file, which loses those
  changes unless you export them first. See `docs/SQLITE_MIGRATION.md` and
  `docs/DISASTER_RECOVERY.md`.
- **Only one process may use a data directory.** A second server, or a
  `migrate-sqlite` or `recovery repair --apply` run, now fails at once with a
  clear message while the first one holds `data/.lanpaper.lock`. Before, two
  processes could write the same database.
- **Sign-in sessions moved into the database.** They are stored in the
  `sessions` table of `data/wallpapers.db`, in the same transactional store as
  the metadata. On the first start, `data/sessions.json` is imported once and
  the users stay signed in. The file is kept as a backup and is no longer read
  after that, so a later sign-out cannot be undone by it. You may delete it
  after you have checked the upgrade.

### Security

- **Database files are owner-only.** `wallpapers.db`, and the `-wal` and `-shm`
  files SQLite creates beside it, are mode 0600. The SQLite switch had created
  the database with the umask default (0644), and it held access tokens and
  session digests. This is fixed; check the mode if you copied the data
  directory with other permissions.
- **Concurrent password checks are bounded.** Every Argon2id evaluation
  allocates 64 MiB, and nothing limited how many ran at once: ten concurrent
  wrong Basic-auth requests reached 668 MB of RSS and a hundred ended in an
  out-of-memory kill. At most one evaluation runs at a time. A request that
  cannot get a slot within five seconds receives `503` with `Retry-After`, and
  does not count as a failed login. The hash parameters did not change. With the
  same hundred attempts, the peak is now about 83 MB (measured on 0.17.0).
  Several simultaneous sign-ins are served one after another, so they take
  longer. The limit is one constant in `middleware/argon_limit.go`.

### Changed

- **Metadata is stored in SQLite (`data/wallpapers.db`).** Every change is one
  transaction that writes only the changed link and its history, playlist and
  rotation rows, instead of rewriting the whole JSON file. One change in a
  3,000-link library takes about 2 ms (12–21 ms before, depending on the run).
  Reads still come from memory, and a failed write is never published to readers. On the first
  start, an existing `wallpapers.json` is imported automatically after a
  checksum-verified backup. The original file is kept and never written again.
  `recovery audit` only reads. `recovery repair` imports a JSON-only installation
  first and then repairs the database, keeping a copy of the database in
  quarantine.
- **Sessions are stored in SQLite.** Only SHA-256 digests are saved, as before,
  in the `sessions` table. Each change replaces the table in one transaction,
  so a sign-out and a restart can no longer disagree.
- **The JSON write path is removed.** The test-only `legacyJSON` switch, the
  JSON writer and its benchmark are gone. Tests run the real SQLite store. The
  JSON benchmarks in `docs/STORAGE_SCALE_BENCHMARK.md` are kept as historical
  numbers.
- **Successful Basic-auth verifications are cached for five minutes.** Scripts
  that send the same credentials on every request no longer pay one Argon2
  evaluation (tens to over a hundred milliseconds of CPU, depending on load) per
  request. A session costs under 1 ms. Only a keyed digest is stored, failures
  are never cached, and a password change invalidates the cache.
- **Idle memory:** the dummy hash used for timing is computed on first use, not
  at start-up. Idle RSS fell from about 75 MB to about 10 MB.
- **Memory after a sign-in is returned to the OS.** A single successful
  password check left the process at about 79 MB instead of 12 MB, and the
  memory was not returned for minutes. The pages are now released at most once
  every 30 seconds, so a lone sign-in gives them back and an attacker cannot
  force more frequent releases. The burst peak (100 wrong passwords) was about
  148 MB with two slots and is about 83 MB with one slot.
- **SQLite WAL size is bounded:** `journal_size_limit` is 64 MiB, so a large
  import does not leave a permanently large write-ahead log on disk.
- **Admin page:** the versioned HTML is cached per file, keyed by its
  modification time and size.
- **Metadata maintenance** (prune and history budget) reads a shared snapshot
  instead of deep-copying every record after each upload.
- **Example deployment** sets `GOMEMLIMIT=768MiB` below the 1 GiB container limit.
- **Lower-priority resource work:**
  - The garbage collector runs with `GOGC=200` unless `GOGC` is set. With 3,000
    links and 4,000 list requests, throughput rose about 15% and p95 fell from
    about 46 ms to 36 ms, for 3–5 MB more peak RSS.
  - Expired sessions are removed from memory and from the `sessions` table by the
    periodic cleaner. The table is written only when something expired.
  - The metadata list loads its history, playlist and rotation rows in three
    set-based queries instead of two queries per link.
  - Checked and left unchanged: the remote-download client is built per request
    on purpose (IP pinning, no connection reuse); the decode path decodes one
    frame and checks dimensions first; static assets already use versioned
    immutable URLs and gzip; regeneration takes one pointer snapshot.
- **`/health` does not report the version,** as before. The version is in the
  startup log and in the build. Public probes should not learn which release to
  look up for known flaws.

### Fixed

- The admin footer showed `v—` instead of the release. It read the version
  from `/health`, which deliberately does not report it. It now reads it from
  `/api/compression-config` for the signed-in administrator. The footer stays
  hidden when no version is available, and a local `dev` build shows `dev`.

### Dependencies

- `golang.org/x/image` v0.46.0 → v0.47.0.
- `github.com/ncruces/go-sqlite3` v0.34.0 → v0.35.6. This pulls in
  `go-sqlite3-wasm/v6` (it was `/v2`). The driver is used only by the optional
  `migrate-sqlite` command.
- `actions/setup-node` v7.0.0 → v7.1.0 in CI and release workflows.

## [0.16.0] – 2026-10-10

### Fixed

- **Signing out cannot be undone by the browser's Basic-auth cache.** The
  `/admin` page now accepts only sign-in sessions; HTTP Basic Auth remains
  available to API scripts. Previously, a desktop browser that had cached
  Basic credentials could reopen the panel immediately after session logout.
- **Logout is now durable or explicitly fails.** If `sessions.json` cannot be
  updated, the server keeps the current session, returns an error and lets the
  user retry. It no longer reports success for a revocation that could be
  undone by a restart.

### Added

- **Sign out on all devices.** Settings → Account can atomically revoke every
  browser session. If persistence fails, all sessions remain valid and the
  operation can be retried; partial revocation is never reported as success.
- **Session lifecycle information.** Settings shows the number of active
  browser sessions and the current session expiry. Persisted sessions now have
  opaque IDs and creation timestamps; existing files migrate automatically
  without collecting IP addresses or user agents.

### Changed

- **Tested disaster recovery.** A new runbook covers complete backup scope,
  checksummed staged restores, drills, audit/repair, corruption and disk-full
  response, credential rotation and safe version rollback. CI now restores a
  destroyed data directory and verifies its durable record in a fresh image.
- **Verifiable release images.** CI now emits SPDX and CycloneDX SBOM artifacts;
  release images carry BuildKit SBOM/provenance attestations and a keyless
  Sigstore signature over the immutable multi-platform digest. Digest-pinned
  verification and deployment steps are documented.
- **Hardened production container profile.** The maintained Compose example now
  defaults to loopback-only exposure, a read-only root filesystem, bounded
  temporary storage, zero Linux capabilities, no privilege escalation and
  CPU/memory/PID limits. It requires an Argon2id credential instead of a
  plaintext password; CI runs the official image under the same isolation.
- **Bounded processing jobs.** Upload and preview work now shares explicit CPU
  and decoded-memory budgets with cancellation-aware queues and pollable
  regeneration progress, while durable publication remains synchronous.
- **Bounded library queries.** The list API now supports validated pagination,
  search, access/media filters and stable sorting; legacy arrays are capped
  with explicit truncation headers and the panel loads bounded pages.
- **Resumable SQLite migration.** An explicit backup-first command now
  validates and imports JSON metadata in checksummed, checkpointed transactions,
  with dry-run, integrity verification and non-destructive rollback.
- **SQLite metadata backend.** A normalized pure-Go backend now implements the
  store contract with WAL, strict foreign-key constraints, atomic transactions,
  integrity checks and online backup while media remains on the filesystem.
- **Wallpaper store boundary.** Application services now receive a
  context-aware CRUD/list/transaction interface, with the durable JSON backend
  covered by reusable conformance and atomic-transaction tests.
- **Measured JSON-store limits.** Reproducible 1k/10k/50k benchmarks now
  publish allocations, serialization and durable-write latency, with a 10k
  supported ceiling and explicit SQLite migration triggers.
- **Offline and retry UX.** The panel now announces connection loss, offers
  reconnect/retry actions, suppresses duplicate uploads and keeps operation
  progress visible without caching administrator or API responses.
- **Validated bulk link import.** Link-list imports now dry-run before
  mutation, persist in bounded atomic batches, expose progress/cancellation and
  produce per-record reports without exporting or restoring token secrets.
- **Accessible overlays.** Dialog stacking, inert backgrounds, focus
  trap/restore, scroll locking, Escape dismissal, announcements and virtual
  keyboard viewport changes now share one tested controller.
- **Frontend feature modules.** Feature code now communicates through an
  immutable capability registry; link-list import/export, upload orchestration,
  and access/history/playlist/settings models are isolated from mutable panel
  state and DOM composition.
- **Frontend state selectors.** Link normalization, query/filter/access
  selection, sorting and incremental-render transitions now live in a tested,
  framework-free module separate from DOM composition.
- **Frontend API module.** Requests, cancellation, typed errors, retryability
  and session expiry now have one native ES-module implementation with optional
  machine-readable server error codes.
- **Injected remote fetcher.** Resolver, transport, clock and temporary storage
  are testable dependencies; network and media-processing concurrency have
  independent bounds while SSRF pinning remains per redirect hop.
- **History and playlist service.** History accounting, rollback/deletion and
  playlist metadata/file cleanup now have one injected invariant owner.
- **Injected upload service.** Upload source processing, atomic publication and
  metadata commit now flow through an App-owned service with typed stage errors.
- **Explicit authentication runtime stores.** Session and token-bucket owners
  can be constructed independently and are isolation-tested. The production
  App references the actual process runtime until request-level injection is
  completed; it no longer advertises unused per-App stores.
- **Application composition root.** Production routes now originate from an
  `App` dependency graph containing immutable configuration, stores, session
  and limiter runtimes, services and structured logging.
- **Token-bucket rate limiting.** Public downloads, uploads/regeneration,
  login failures and publish-key failures now use independent continuously
  refilled budgets with bounded bursts and warnings for disabled limits.
- **Security parser fuzzing.** Regression-seeded, size-bounded fuzz targets now
  cover multipart input, routes, forwarded/origin headers and persisted media
  metadata normalization.
- **Accessibility and WebKit CI.** Browser checks now include axe,
  keyboard/focus restoration, narrow 200% zoom, long translations and Desktop
  Safari-compatible WebKit behavior.
- **Broader browser workflows.** Desktop and phone E2E now exercise the media
  lifecycle, access/token changes, history, playlists, link-list migration,
  deletion and multi-tab session expiration.
- **Optional operational metrics.** `METRICS_ENABLED=true` exposes an
  administrator-authenticated `/metrics` endpoint with bounded-cardinality
  request, upload, session, persistence, rate-limit and disk signals.
- **Structured redacted logging.** Runtime logs now use console-readable
  `log/slog` records with stable event names and centralized secret-attribute
  redaction; legacy messages are bridged during migration.
- **Offline storage repair.** `lanpaper repair --dry-run` plans safe changes;
  `--apply` quarantines unreferenced files, journals operations, backs up
  metadata and repairs recoverable references under an exclusive lock.
- **Read-only storage audit.** `lanpaper audit` reports missing, orphaned,
  temporary, invalid and metadata-drifted media in text or JSON without
  modifying storage.
- **Explicit upload transactions.** Upload publication now enforces ordered
  validate, stage, publish, metadata commit and finalize/rollback boundaries,
  with reverse-order rollback under injected failures.
- **Durable persistence fault injection.** Session and wallpaper metadata now
  share a tested atomic-write path covering write, sync, close, rename and
  directory-sync failures without permission-dependent tests.
- **Argon2id administrator credentials.** `ADMIN_PASSWORD_HASH` now takes
  precedence over the deprecated plaintext `ADMIN_PASS`/JSON `adminPass`.
  `lanpaper hash-password` reads a password from standard input and emits a PHC
  value. Credential rotation invalidates fingerprinted browser sessions;
  legacy session files receive a one-time compatibility migration.
- **Unsafe outbound TLS opt-outs are separated.** Self-signed remote media can
  be enabled without also disabling HTTPS-proxy certificate verification, and
  vice versa. The broad `INSECURE_SKIP_VERIFY` switch remains as a deprecated
  compatibility alias for one release.
- **Protected media no longer triggers a browser Basic-auth prompt.** `auth`
  links accept the normal admin session cookie or a Basic `Authorization`
  header sent preemptively by a script, but never issue `WWW-Authenticate`.
  This prevents origin-wide cached browser credentials from continuing to
  authorize API calls after session logout.

## [0.15.1] – 2026-10-09

Security hardening from an internal audit. Behaviour changes are listed under
**Changed**; upgrading is a container restart.

### Security

- **Client address comes only from the rightmost `X-Forwarded-For` entry.**
  `X-Real-IP` is no longer read at all. Before, a client could send
  `X-Real-IP` through a trusted proxy that does not overwrite it and appear as
  any address, which bypassed the `local` access level and the per-client rate
  limit and login lockout.
- **Publish keys cannot replace existing media.** `POST /api/upload` with a
  publish key and `mode=replace` (the default) on a link that already has media
  now returns `403`. Keys can still create links, upload a first file and append
  playlist items. Admin uploads are unchanged.
- **MP4 detection checks the brand.** A file is stored as MP4 only if its `ftyp`
  box declares a known video brand as major or compatible brand. Before, any
  file with `ftyp` at offset 4 was accepted and served as `video/mp4`.
- **Runtime image requires zlib 1.3.2-r1** (CVE-2026-85091). The Alpine base
  ships 1.3.2-r0.

### Added

- **Sign-in form for the admin panel.** Installed PWAs have no Basic Auth
  password prompt, so on iOS they showed "Unauthorized" with no way to sign in,
  and deletes failed silently. `/admin` now shows a sign-in form that sets an
  HttpOnly session cookie (`SameSite=Lax`, 14 days). Basic Auth keeps working
  for scripts. An expired session reloads into the sign-in form.
- **Sign out** in Settings → Account ends the session on the server as well.
- **Sessions survive a restart.** Only SHA-256 digests are written, to
  `data/sessions.json` (mode 0600, written atomically). A session that cannot be
  saved is not issued, so a sign-in never succeeds without being persisted.
- **Browser tests for sign-in** (`tests/e2e`, Playwright). CI runs them in the
  `e2e` job on desktop and phone-sized viewports.

### Changed

- `GET /health` no longer returns the `version` field.
- Access-token generation fails the request instead of ignoring a failed read
  from the system random source.
- Static assets referenced by the admin page carry a content hash (`?v=`) and
  are cached for a year. Other URLs still revalidate.
- The external gallery listing is cached for 10 seconds.
- Preview regeneration runs two previews at a time.
- Proxy setup: configure `X-Forwarded-For` (append or overwrite) instead of
  `X-Real-IP`. The nginx example is updated; the Caddy example no longer needs
  `header_up X-Real-IP`.

### Performance

- `GET /api/wallpapers` no longer copies every record on each request.
- Metadata writes no longer block readers while the file is written.
- The rate limiter's counters are split across 64 locks.
- Upload forms are streamed to disk instead of being parsed into memory first.

## [0.15.0] – 2026-10-09

A visual release for the 2.0 panel: a monochrome default with the colour kept
in the accent palettes, a new minimalist logo, and a tidier header, list and
card layout. No data or URL behaviour changes; the palette a user has already
chosen is kept. Users who never picked one see the new Mono default. Upgrading
is a container restart.

### Changed

- **New minimalist logo**: a network mark (one node linked to four) in the
  favicon, the header, the logo files and the PWA icons.
- **The panel is monochrome by default.** The accent and the status colours
  are neutral; colour comes only from the Accent palettes in Settings. Mono is
  the default, and Indigo, Sage, Clay, Graphite and Ocean keep their colours.
  Destructive actions stay red.
- **Softer shadows** on cards, the header and the buttons.
- **Header controls share one height**: the grid/list switch, the theme and
  settings buttons and "New link" sit on the same line.
- **The list/grid switch animates**: a sliding highlight under the active view
  and a short fade of the cards.
- **The card menu (⋯) is always visible** as a bordered button at the end of
  the card's title row.
- **List rows are aligned in columns**: metadata, tags, access and the menu sit
  on the same vertical lines in every row.

### Fixed

- **The search field on phones is full width**, so its placeholder is no longer
  cut off; filters sit on the line below and still scroll.
- **The metadata line on phones and in tiles** no longer cuts a value in the
  middle: the type and size stay whole, the resolution is hidden in the phone
  tile, and the date is hidden on phones as before.
- **The "1 in playlist" badge on a thumbnail** shrinks with an ellipsis instead
  of overflowing the frame.

## [0.14.1] – 2026-10-08

A fix release for the 2.0 panel: the strings it looked up but never had, the
phone layout, the header, the typography and one reverse-proxy setting — plus a
pass over the whole application that repaired dragging files onto the panel,
bulk pinning, the version links, the access counters and the design stand. Two
query parameters of `GET /api/wallpapers` are validated instead of ignored and
the manifest is served with its own media type; no data or URL behaviour
changes, upgrading is a container restart.

### Fixed

- **Twenty-two interface strings no longer show as raw keys.** The 2.0 panel
  asks for `sc_search`, `sc_new`, `sc_theme`, `sc_view`, `sc_select`,
  `sc_close` (settings sheet), `access_public_hint`, `access_local_hint`,
  `access_token_hint`, `access_auth_hint` (access levels), `filter_all`,
  `filter_playlist`, `filter_pinned` (filter chips), `pin`, `unpin`,
  `bulk_pin`, `bulk_unpin`, `pinned_toast`, `unpinned_toast`,
  `upload_success`, `append_success` and `search_placeholder_short`, none of
  which existed in `static/i18n/*.json`. Without a dictionary entry `t()`
  falls back to the key itself, so the sheet, the chips, the card menu and the
  toasts printed identifiers instead of words. All six languages now carry
  all 219 keys, and the phone-width placeholder is two characters shorter on
  purpose.
- **`tests/i18n.test.cjs` finds this class of defect again.** It matched only
  `t('key')` and `data-i18n` attributes, while the panel builds its labels
  from arrays, ternaries and lookup tables (`['t', 'sc_theme']`,
  `t(pinned ? 'unpin' : 'pin')`, `t(SORT_LABELS[…])`, `t('palette_' + name)`).
  The test now inventories every snake_case literal in `admin.html`,
  `static/js/*.js` and `static/sw.js`, checks the argument list of every
  `t(…)` call, walks the domain of keys assembled from a constant
  (`PALETTES`), and verifies the narrow-screen `*_short` variants. Keys that
  deliberately are not translations are listed with a reason.
- **The accent swatch draws its selection ring around the swatch.** The
  hidden radio was `position: absolute; inset: 0` without explicit sizes; an
  `input` is a replaced element, so it stayed at its intrinsic ~15 px in the
  top-left corner and the ring was drawn there instead of around the 34 px
  circle.
- **The phone layout no longer scrolls sideways.** Four segment tabs
  (media/versions/playlist/access) and the three theme options could not
  shrink below their text width and pushed the page wider than the screen:
  the rows scroll on their own now (`max-width: 560px`), and `html` clips
  accidental horizontal overflow (`overflow-x: clip`, which — unlike
  `hidden` — keeps the sticky header working). The header itself lost the
  app name and the 44 px tap targets below 400 px, where five icon buttons
  and the wordmark no longer fit in one line, and the drag-and-drop frame
  caps its width and breaks long file names.
- **Header buttons have no tooltips any more.** A `[data-tip]::after` above a
  sticky header is pushed off the top edge and, at the right edge, widened the
  document — the source of the sideways scroll on desktop. `aria-label`
  stays, so the buttons still have accessible names.
- **The settings and theme icons are the 0.12.1 ones again.** The hand-drawn
  gear (`ICONS.gear`) was a twelve-pointed star with uneven radii that read as
  crooked at 17 px; it and the moon (outer and inner arc of different radii,
  8.5 and 8.6) are the Feather outlines the 0.12.1 panel used.

- **Dragging files onto the panel uploads them again.** `static/js/app.js`
  declared `createLinksFromFiles` twice: the second, optimistic definition — no
  request at all, `hasImage: true`, an empty `imageUrl` — won by hoisting, so a
  dropped file produced a phantom tile named after the first path segment, no
  `/api/upload` call, and a `404` after the reload. The dead copy is gone; the
  surviving one is what the drop handler, the empty state and `#filePicker`
  reach.
- **Bulk pin and unpin change the links the button names.** The filter was
  `l.pinned !== !anyUnpinned`, which selected the links that were *already* in
  the wanted state: «Закрепить» pinned the pinned ones and left the rest
  untouched, and «Открепить» (a fully pinned selection) did nothing at all.
  Only the selected links whose `pinned` still differs from the label are
  toggled now.
- **The Open button of an archived version opens that version.** Every history
  row called `openMedia(link)` and therefore served the current file; the row
  opens `/{name}?v=N` now, while the live row keeps the plain URL.
- **Access counters survive a rename.** `storage.RenameStats` moves the
  counters with the link (and merges them when the new name still had counters
  from a deleted link), so a renamed link no longer reads as «Обращений пока не
  было» and a new link under the old name cannot inherit another link's
  traffic. Covered by the new `storage/stats_test.go`.
- **The counter map's bound works again.** `RecordHit` read `LoadOrStore`'s
  second result as "created" while it actually reports "already existed", so
  `trackedLinks` grew only on the race path while `ForgetStats` decremented it
  on every deletion: the number drifted negative and the 10 000-name cap never
  triggered.
- **A link without media no longer shows 1 January 1970.** `modTime` is `0` for
  those records and `formatRelative(0)` fell through to the date formatter.
  `formatDate` and `formatRelative` return «—» for a zero stamp — the same
  marker `formatBytes` uses.
- **The rotation interval is formatted in the reader's language.**
  `toFixed(1).replace('.', ',')` put a comma into the English panel («1,5 h»);
  the value goes through `Intl.NumberFormat` now.
- **The panel tells image, PNG and video apart by `mimeType`, not by
  `category`.** `GET /api/wallpapers` reports the stored file extension in
  `mimeType` (`png`, `mp4`) and the *user* category in `category`
  (`tech`/`life`/`work`/`other` — and `other` is what the panel's own create
  dialog stores), but the panel compared `mimeType` with `image/png` and read
  the media kind out of `category`. A link with a file therefore printed «—»
  instead of `PNG` or `MP4`, a transparent PNG was cropped (`cover`) and got no
  checkerboard background, the «Видео» chip and the play badge stayed empty for
  every video made in the panel, and such a tile pulled the video itself into
  an `<img>` through `/api/preview/{name}` — the server keeps no poster for a
  video and answers with the file, which could only fail. The kind, the
  checkerboard, the chips and the frame now all come from `mimeType`, and a
  video frame is never requested.
- **`design/v2` has its fonts back.** The stand still pointed at the deleted
  `manrope-*`/`unbounded-*` files, rendered in a system font and made
  `tools/build-standalone.py` exit with `FileNotFoundError`; it uses Golos Text
  again and `standalone.html` is rebuilt (816 KB, no external requests).
- **The theme button and the gear move exactly the way 0.12.1 moved them.**
  The button keeps both glyphs stacked (`svg.theme-icon`, 17 px, absolutely
  positioned) and the visible one is chosen by CSS from `html[data-theme]`,
  which `prepaint.js` sets before the first paint; the leaving glyph goes to
  `scale(0.5) rotate(-90deg)` while the arriving one returns to
  `scale(1) rotate(0)` (0.2 s opacity, 0.25 s transform). The gear turns 90°
  while the settings sheet is open, driven by `body.settings-open`, which
  `openOverlay()`/`closeOverlay()` toggle from the `data-sheet` attribute. An
  earlier attempt in this series swapped `data-icon` at runtime and pulsed it
  with an `is-swap` keyframe; both are gone. The sun is still the 0.12.1
  (Feather) outline — circle r=4.5 and eight rays from r=8.5 to r=10.5 — and
  the settings sheet labels its three modes with a sun, a moon and a monitor.
- **The remaining icons answer the pointer.** Every icon button lifts its glyph
  slightly on hover and presses it down on click; `+` folds over, the refresh
  arrows half-turn, the trash tips, the copy glyph hops after a successful
  copy, the selection check grows out of the centre and the video play mark
  breathes. Every animation is short, sits in the stylesheet (the panel runs
  under a CSP without inline styles) and is switched off by
  `prefers-reduced-motion`. The gear, the sun and the moon deliberately keep
  the 0.12.1 motion instead of a hover gesture.
- **Browser chrome, document language and shortcuts follow the panel.** Three
  more defects from a second audit pass. (1) `<meta name="theme-color">` had
  only `media`-attributed variants, so a manually chosen dark panel kept a
  light status bar on phones; `applyTheme()` — and `prepaint.js`, before the
  first paint — now writes the effective colour into both tags. (2) `<html
  lang>` stayed `en` for a Russian or German UI because only `setLang()` wrote
  it; `applyTranslations()` owns the attribute now. (3) The keyboard shortcuts
  fired behind an open dialog: pressing `n` while the create form was open
  called `openCreateDialog()` again, `openOverlay()` closed the previous
  dialog, and everything typed into it was lost. The handler returns early
  while an overlay is up (Esc and Tab belong to the overlay). The service
  worker precache generation moved to `lanpaper-static-v9` so offline copies of
  the changed stylesheet and scripts are replaced on the next visit.
- **The settings gear announces whether its sheet is open.** The button carries
  `aria-expanded`/`aria-controls`, both kept in step with the sheet, so a
  screen reader can hear the state it toggles.
- **A large file is no longer cut off on a slow link.** Every response ran
  under the server's 120-second write timeout, which is sized for an API call:
  a 50 MB video at 256 KiB/s needs longer, and the connection was closed
  mid-file. Media responses — the public file, its `?v=`/`?i=` variants, the
  panel preview and the gallery file — now extend their own deadline to fit the
  size they have to send (at 256 KiB/s, capped at 15 minutes), so a client that
  reads slowly still receives the whole file, while one that stops reading
  loses the connection exactly as before. Covered by
  `handlers/public_test.go:TestMediaWriteBudgetFollowsTheFileSize`.
- **HEIF and AVIF photos are no longer stored as videos.** The `ftyp` shortcut
  that accepts camera MP4 brands (`isom`, `iso2`, `avc1`, `M4V`…) also accepted
  the ISO-BMFF image brands: a photo from an iPhone or an image downloaded as
  `.avif` was stored as `.mp4` and served as `video/mp4` — a tile no browser can
  play, while the build before that shortcut simply refused it. The image
  brands (`avif`, `avis`, `heic`, `heix`, `heim`, `heis`, `hevc`, `hevx`,
  `hevm`, `hevs`, `mif1`, `msf1`, `msix`, `mshf`) are named and rejected again with `400 Invalid
  or unsupported media file`; MP4 brands are untouched. Covered by
  `handlers/upload_test.go:TestInspectMediaFileAcceptsAllMP4Brands`.
- **The panel no longer claims a success it does not have.** `execCommand("copy")`
  returns a boolean and its result was ignored, so a refused copy still said
  «Скопировано»; the bulk button called that per link and then toasted a total,
  printing «Скопировано» twenty-one times for a twenty-link copy. `copyText()`
  now returns the real result, the bulk copy prints one toast and only when the
  clipboard agreed. The upload toast lived 1600 ms — shorter than any real
  upload, which made the panel look idle and invited a second send — and is held
  until the request finishes. Bulk delete dropped every selected name from the
  list whatever the server answered; a refused `DELETE` left a link that still
  exists on disk hidden until a reload. Covered by two contract tests
  («copying reports the truth…», «a link the server refused to delete stays on
  screen»).

### Changed

- **The interface is set in Golos Text.** Manrope (latin + cyrillic) and
  Unbounded (logo only) — 39 KB + 9 KB — are replaced by one variable
  Golos Text 400–900 in the same two subsets, 60 KB, SIL OFL 1.1, fetched
  from `@fontsource-variable/golos-text`. The display face is the same family
  set tighter, so `--font-display` no longer loads a second file; headings and
  the wordmark carry a little more weight and less tracking instead. The
  service worker cache generation moved with the assets
  (`lanpaper-static-v8` here, `lanpaper-static-v9` after the icon and theme
  work below), and `tests/sw.test.cjs` now derives the fonts it expects from
  the stylesheet's `@font-face` rules instead of naming them.
- **A trusted proxy that forwards no `X-Forwarded-Proto` no longer turns the
  panel into a wall of `403`s.** Such a proxy leaves the external scheme
  unknown (the browser sees `https://host`, the connection to the server is
  plain HTTP), and the CSRF check compared the Origin's scheme with `http`.
  When the proxy is listed in `TRUSTED_PROXY` and the browser itself marks the
  request as same-origin (`Sec-Fetch-Site: same-origin`), a matching host and a
  port that fits the other scheme are accepted now; cross-site, same-site,
  other-host, other-port and header-less requests are rejected exactly as
  before, and a forwarded `X-Forwarded-Proto` still wins over the guess.
  `config.ApplyTrustedProxy` is public so a test (or a future settings reload)
  can refresh the parsed list.
- **`TRUSTED_PROXY` accepts a comma-separated list of IPs and CIDRs.** One
  address was not enough as soon as a proxy reached the container through more
  than one hop: a Docker container sees the bridge gateway, not the proxy's LAN
  address, so `TRUSTED_PROXY="192.168.20.1,172.24.0.1"` is what makes rate
  limiting, the login lockout and the `local` access level see the real client
  IP. Entries that do not parse are dropped with a warning naming the entry,
  the remaining ones stay in effect, and `IsTrustedProxy` matches against any
  of them. The CSRF rejection line now prints `X-Forwarded-Host` as well and
  names the address to add (`set TRUSTED_PROXY=172.24.0.1`), because that
  `403` is almost always a proxy that rewrites `Host` rather than an attack.
- **`GET /api/wallpapers` validates its filters.** `has_image=1` used to mean
  `false` (`want := hasImg == "true"`, and every other value read as false) and
  an unknown `sort=…` silently sorted by creation date. `has_image` accepts
  `1/0/true/false` and `sort` accepts `created/updated`; anything else is a
  `400` (`Invalid has_image`, `Invalid sort`).
- **The manifest is served as `application/manifest+json`** — the `.json`
  extension gave it `application/json`, which Chrome warns about — and its
  `theme_color` and `background_color` are the panel's `#f5f6f9` instead of
  `#f3f2f7`.
- **The concurrent-upload `429` carries `Retry-After: 5`**, as `docs/API.md`
  already promised, and a non-`POST` probe of `/api/upload` or
  `/api/regenerate-previews` no longer spends the upload rate budget: the
  method is checked before the limiter.
- **`POST /api/link/{name}` answers `405` with `Allow: PATCH, DELETE`** instead
  of `404` — the path is routed, only the method is wrong.
- **One Basic-auth realm.** The panel asked for `realm="Admin"` and an
  auth-level link for `realm="Link"`, so a browser could ask twice for the same
  credentials; both send `realm="Admin"` now.
- **The import dialog counts what will be created** — the links missing on the
  server, not every link in the file — says so when nothing is missing, and the
  success toast reports how many links were created; a partial failure says how
  many were not.
- **Selecting several files for one link is no longer silent.** In the playlist
  (`append`) every selected file becomes an item (one request each, in order);
  for a plain replace the first file is used and the toast says how many were
  skipped. The picker keeps `multiple`, because the empty state creates one
  link per file.
- **Dead style from the stand no longer ships.** `style.css` carried rules for
  a history-usage meter, an icon variant of a picker thumbnail and a footer
  spacer that the panel never renders (the versions tab shows a text hint,
  because the server does not publish the history budget), plus the
  `card__frame--failed` hook that no stylesheet ever described. The rules stay
  in the `design/v2` snapshot, which does use the meter.

## [0.14.0] – 2026-10-08

The admin panel is rebuilt on the `design/v2` stand: the same capabilities as
0.12.1 in a quieter, denser interface, plus replacing media from a URL or from
the files already on the server, version rollback without leaving the panel,
five muted accents and six fully translated languages. The Go side carries the
two changes that were already waiting in `main`: WebP encoding in pure Go (no
CGO, no C toolchain in the image) and a rollback for links that `autoCreate`
made before an upload failed.

### Changed

- **The admin panel is rebuilt on the `design/v2` layout.** `admin.html`,
  `static/css/style.css`, `static/js/app.js`, `static/js/export-import.js` and
  `static/js/settings-menu.js` are the port of the second stand: a sticky
  two-line header, filter chips with counts, a 12-tile grid with "Show more", a
  permanent link panel with media/versions/playlist/access tabs, five muted
  accents, light and dark themes and a touch-sized phone layout. Every request
  goes to the same API as before — `GET /api/wallpapers`, `POST /api/link`,
  `PATCH /api/link/{id}` (`newLinkName`, `accessLevel`, `rotate`, `rotateToken`,
  `removeItem`), `DELETE /api/link/{id}`, `/pin`, `/rollback`,
  `/history/{v}`, `POST /api/upload` (device file, remote URL or a file already
  on the server), `/api/external-images`, `/api/preview/{id}`,
  `/api/compression-config`, `/api/regenerate-previews`. The six
  `static/i18n/*.json` files now carry the panel's 197 keys — the same set in
  every language, checked by `tests/i18n.test.cjs`.
- **The panel still lives under the strict CSP.** The inline pre-paint script
  became `static/js/prepaint.js`, and no markup carries a `style` attribute any
  more: `script-src 'self'; style-src 'self'` keeps working without
  `'unsafe-inline'`, and dynamic values (meter fill, accent samples) are set
  through the CSSOM. `static/sw.js` moves to `lanpaper-static-v7` and precaches
  the new file; caches of older versions are still deleted on activation.
- **Three details of the mock-up are done differently, because the API does not
  carry the data.** The version tab shows the link's own archive size and
  `HISTORY_LIMIT` instead of a share of the global `HISTORY_MAX_MB` budget (the
  server does not publish it); the tile metadata shows a frame's real pixel size
  once its preview has loaded, and no video duration (neither is in
  `/api/wallpapers`); the server-file gallery lists names with previews rather
  than dimensions and file sizes (`/api/external-images` returns names only).
- **WebP encoding is pure Go.** `github.com/chai2010/webp` (CGO, a vendored
  libwebp 1.4.0) is replaced by `github.com/SeriousBug/webp-go-pure` v1.2.0
  (MIT, no C toolchain, no shared library). Go 1.26+ can build the project
  without a C compiler, the Docker image needs no `gcc`/`musl-dev` and sets
  `CGO_ENABLED=0`. Memory at the 36 MP limit drops from 350 MB to 174 MB peak
  (283 MB → 100 MB resident) and uploads finish ~28 % faster; thumbnails are
  about 14 % larger and re-encoded media about 9 % larger at the same quality
  setting.
- **A failed upload no longer leaves an empty link behind.** `autoCreate`
  created the link before the media was validated, so a rejected file (or an
  append to a link that has no media yet) kept the new link in the panel until
  it was deleted by hand. The link is now rolled back when the request fails.

### Added

- **A second admin redesign stand: `design/v2/`.** A clickable prototype of the
  panel rebuilt from its tasks rather than patched from the previous mock-up: a
  sticky header with search and filter chips (type, pinned, access, sorting), a
  compact media tile with two controls instead of six, a permanent link panel
  with media/versions/playlist/access tabs, five muted accent palettes, light and
  dark themes and a touch-sized mobile layout. `design/v2/screens.html` shows the
  same screen in live 1440 / 834 / 390 px frames, and
  `design/06-redesign-v2.md` holds the audit of 0.12.1, the contrast table and
  the file-by-file migration plan. `design/v2/standalone.html` (799 KB,
  `tools/build-standalone.py`) is the same mock-up as one file with the styles,
  scripts, fonts and demo frames inlined, for viewers that show a single file.
  The Go code and the panel's own files stay untouched by the stand itself: the
  port to `admin.html` and `static/` is the change listed above, on top of the
  same audit. Contrast of every palette pair is checked by
  `node design/v2/tools/check.mjs`.
- **The prototype also answers what 0.12.1 does not do.** The library is drawn in
  chunks of 12 with a "Show more" button and a "showing 12 of 20" counter instead
  of rendering every tile at once; a failed `/api/wallpapers` request gets its own
  error state with a "Retry" button instead of an empty library; media can be
  replaced from a URL (validated: `https?://`, 2048 characters, known
  extensions) or from the files already on the server, not only by uploading;
  every replacement archives the previous file into the version history up to
  `HISTORY_LIMIT`; the playlist stops at `PLAYLIST_MAX` with the limit spelled
  out before the click; the version tab shows the history budget and disables
  deletion when there is nothing to delete; the link id format is reported as
  you type and the id is checked for availability 250 ms later;
  filter chips carry counts; hotkeys gained `t`, `g` and `s` next to the existing
  ones; and a newly created, renamed or uploaded link is revealed and highlighted
  instead of landing past the rendered window; the sort chip is labelled with
  the chosen order instead of the raw state key; and picking one of the four
  languages the mock-up does not translate yet says so out loud instead of
  silently keeping Russian. Bulk access changes were considered and dropped:
  the API has no batch endpoint, and one button over many links can open more
  than intended. The list of behaviour changes — and what deliberately stays as
  it is — is section 11-бис of `design/06-redesign-v2.md`.
- **The mock-up has some depth back.** Cards were flat: a hairline border and
  nothing else, which read as stickers on the page. Each surface now has its own
  height — the tile rests on a soft shadow along its bottom edge, lifts 2 px and
  widens it under the cursor, the loading skeleton wears the same shadow so the
  grid does not "sink" while it loads, and the sticky header casts a soft shadow
  downwards so the content reads as passing under it rather than being cut by a
  line. In the dark theme a shadow is nearly invisible, so height there is shown
  by a 1 px light lip (`inset 0 1px 0 rgba(255,255,255,.05)`) instead. Accent
  buttons keep a soft shadow of their own colour; nothing glows, and no shadow
  is animated except the tile lift, which is off on touch screens where hover
  sticks after a tap. Tokens: `--shadow-card`, `--shadow-card-hover`,
  `--shadow-bar`, overridden per theme like the rest.
- **The stand was re-read line by line before any of it moves into the app, and
  eleven bugs came out of it.** Eight would have shipped invisibly: the panel
  renderer closed *any* overlay instead of its own (so opening settings while the
  panel was open silently killed the panel, and switching language in the
  settings closed the panel it lived in); translation placeholders were
  substituted with `String.replace`, so a link name containing `$&` or `$'` would
  print a fragment of the template; `Intl` formatters were built on every call —
  320 constructions per 20 list redraws, now zero, cached per language; size units
  and the type/size/changed/version labels were Russian literals shown even in the
  English interface; the chip row was rebuilt wholesale, dropping keyboard focus
  and `scrollLeft`; renaming a link lost its selection and desynchronised the bulk
  counter; an evicted toast kept its timer and touched a removed node; and
  `dismiss` could run twice. The last two came from the harness itself. The same
  pass measured the result — 4–15 ms, typically ~8, of work per 12-card redraw, zero node growth
  over 30 open/close cycles — and confirmed the application needs no security
  rework: SSRF is closed by `ResolvePublicURL` plus a pinned transport, paths go
  through `os.OpenRoot`, public media carry `nosniff` / `X-Frame-Options: DENY` /
  `Referrer-Policy: no-referrer`, tokens are compared in constant time and never
  exported. Two things must change in the app during the port: `formatBytes`
  (`static/js/app.js:2339`) hard-codes `KB/MB/GB` regardless of language, and
  `static/i18n/*.json` has no keys for the panel's Type / Size / Changed /
  Version labels. Details in section 11-тер of `design/06-redesign-v2.md`.
- **Three bugs the mock-up showed only on screen.** Wrapper elements
  (`.choice__body`, `.row__body`, `.vrow__body`) were flex children without a
  `display`, so the `span`s inside stayed inline and the bold title ran straight
  into its description — "PublicAvailable to anyone with the link" — in the
  access options, the "Replace media" rows and the version rows. The panel's
  tabs switch `aria-selected`, but only `aria-pressed` and `aria-checked` were
  styled, so the active tab was never highlighted. And the tab strip had no
  surface or edge of its own while the scrollable body started flush against it,
  so on scroll the content was cut off right under the pill, full-bleed next to
  it. All three are `ui.css` only: wrappers became columns, the selector gained
  `aria-selected`, and the strip got its own bottom border, an 8 px gap and the
  header shadow, with the line under the panel title removed via
  `.sheet__head:has(+ .sheet__tabs)`. A sweep of every container built in
  `app.js` (looking for wrappers whose CSS sets no `display`) and of every
  attribute the script writes found no other case.
- **The mock-up no longer needs `:has()`, and twelve dead rules are gone.**
  It turned out the selected access level and its focus ring hung on
  `:has(input:checked)` — while the application's own stylesheet does not use
  `:has()` even once. Ported as it was, that would have smuggled a new browser
  requirement into the panel, silently: an unsupported selector just shows
  nothing. The state now lives in the `is-checked` class the script was already
  writing (the list re-renders on every change, so the class tracks the radio),
  and the focus ring moved to the sibling selector
  `input:focus-visible + .choice__mark`, the same trick the mock-up's other
  native fields use. The tab strip's `:has(+ .sheet__tabs)` went the same way —
  the strip now covers the header's hairline with its own surface
  (`margin-top: -1px`). A runtime class audit — the sweep opens every state and
  collects the classes actually present, 192 of them — found twelve rules from
  earlier iterations with no markup behind them: five `.badge--*` variants
  (`badge--accent` is the one in use), `.btn--ghost`, the `.dropzone` block with
  its captions, `.foot__hint`, `.is-active` and `.is-over`; all removed, along
  with the dead half of `.icon-btn.is-active`. The audit is repeatable: it also
  catches names built by concatenation, so it cannot mistake a live rule for a
  dead one. Harness grown to match: layout rules jsdom cannot compute (40),
  build checks (30), state checks (33), flow checks (25), all run over the page
  and the single-file build. Measured after the changes: ~8 ms per 12-card
  redraw, zero `Intl` constructions, no node growth over 30 open/close cycles.
- **The mock-up survives a narrow screen and a wide list view.** On a phone the
  header keeps the application name (it used to vanish, leaving a row of icons
  with no clue what panel this is) and the link counter moves to the page title
  instead of disappearing, while the floating "New link" button no longer covers
  the last row — the content reserves 96 px for it. The list view is a single
  column at every width now: the rule was `.grid--list`, one class, and the
  `.grid` column rules in the media queries below it won on specificity, so on a
  wide desktop "list" stayed a grid with the cards merely turned into rows. It
  is `.grid.grid--list` and a real row now — thumbnail on the left, name, meta
  and badges on one line, and the access switch pinned to the right edge at
  176 px instead of stretching across the row. That switch is drawn only where
  the row is wide (≥ 721 px) and replaces the access badge there rather than
  sitting next to it, so the same fact is no longer stated twice; on a phone the
  badge speaks and the switch is gone. A frame whose file fails to load is shown
  as "no file" instead of a torn-image icon.

## [0.12.1] – 2026-10-04

A rollback release. The admin redesign published as 0.13.0 broke the panel
layout in normal use, so the presentation returns to exactly the 0.12.0 state.
Nothing else moved: no Go code changed, and the API, the stored data, the
access levels and every existing URL behave as they did in 0.12.0.

### Changed

- **The admin panel is back to the 0.12.0 interface.** The tile grid, the
  permanent card footer (`Change ▾ · Panel · ⋯`), the previews fitted into a
  16:9 frame, the five accent palettes and the animated icon set are reverted.
  `admin.html`, `static/css/style.css`, `static/js/app.js`,
  `static/js/settings-menu.js`, `static/sw.js` and the six `static/i18n/*.json`
  files are byte-identical to 0.12.0 again; hover actions on the preview, the
  access row in the card and the gallery/list toggle all work as before.
- **The service worker cache generation is `lanpaper-static-v6` again.** An
  installed PWA that picked up `v7` from 0.13.0 deletes that cache when the
  rolled-back `sw.js` activates — `activate` purges every `lanpaper-*` cache
  except the current one — so no stale stylesheet survives the downgrade.
- **0.13.0 is superseded.** `ptabi/lanpaper:0.13.0` still contains the
  redesign; `:latest`, `:0.12` and `:0.12.1` do not. Update to 0.12.1 (or
  re-pull `latest`) to get the working panel back.

### Added

- `design/` stays in the repository: the UI/UX audit, the design tokens and the
  clickable prototypes that the redesign was built from, so a second attempt
  starts from them rather than from scratch. Nothing under `design/` is served
  by the application, and the directory is excluded from the Docker build
  context.
- `tests/i18n.test.cjs` keeps the six translations in step: the same key set in
  every language, no empty or untranslated values, every key referenced by
  `admin.html` and the scripts present in all six files, and `{{placeholder}}`
  names preserved. The checked key list matches the reverted interface.

## [0.12.0] – 2026-10-03

Everything in this release is off by default or backwards compatible: an
existing `data/` directory, an existing `wallpapers.json` and every existing URL
keep working unchanged, and a link that uses none of the new features is stored
and served exactly as before.

### Added

- **Version history and rollback.** Replacing a file archives the one it
  replaced in `data/history/{link}/{version}.{ext}`. Archived versions stay
  reachable as `/{name}?v=2`, are listed by `GET /api/link/{name}/history`, can
  be restored with `POST /api/link/{name}/rollback` and dropped one by one with
  `DELETE /api/link/{name}/history/{version}`. A rollback archives the file it
  displaces, so restoring version 2 of a link at version 4 makes the live file
  version 5 and keeps version 4 — a rollback can always be rolled back. The
  thumbnail is regenerated from the restored file.
  - Defaults: `HISTORY_LIMIT=3` versions per link and `HISTORY_MAX_MB=512` as a
    budget shared by all links. `HISTORY_LIMIT=0` restores the previous
    replace-only behaviour and writes no archive at all.
  - When the budget is exceeded, the oldest archives across every link are
    dropped first, in the background pass that already pruned media. The pass
    recomputes the total from the metadata before deciding, so a missed counter
    update heals itself.
  - Renaming a link moves its archive; deleting a link deletes it.
- **Playlists and rotation.** One URL can now serve several files.
  `POST /api/upload` with `mode=append` stores a file as a playlist item in
  `data/items/{link}/{id}.{ext}` and leaves the live file untouched, so every
  existing embed keeps showing what it showed. Items are addressable as
  `/{name}?i=2` (`?i=0` is always the live file) and removable with
  `PATCH /api/link/{name}` and `{"removeItem":2}`. `PLAYLIST_MAX` (default 8,
  maximum 64) caps the list and answers `409` when it is full.
  - `PATCH /api/link/{name}` also accepts
    `{"rotate":{"enabled":true,"interval":300,"order":"random"}}`. Fields are
    merged, so toggling `enabled` keeps the interval and the order;
    `interval: 0` restores the default of 60 s, and any other value must be
    5–86400 s.
  - Rotation is **stateless**: the position is derived from
    `floor(now / interval)` (sequential) or a stable FNV hash of the link name
    and that window (random). No goroutine, no persisted cursor, no extra
    request-time I/O, the image cannot flicker inside one window, and two
    replicas reading the same `data/` directory always agree.
  - Playlist items get no thumbnail on purpose: a WebP per item would multiply
    upload CPU and disk for metadata nobody looks at.
- **Publishing without the admin login.** `PUBLISH_KEYS` (comma-separated,
  16+ characters, at most 32 keys) authorizes `POST /api/upload` and
  `POST /api/link` only, via `X-Api-Key` or `Authorization: Bearer`. Renaming,
  re-scoping, pinning, listing, rolling back and deleting still need Basic Auth,
  so a leaked key can publish but cannot read or destroy the library.
- **`autoCreate=1` on upload** creates the link and pushes its first file in one
  request — what a webhook or a cron job needs. Optional `category` and
  `accessLevel` fields are validated before the link is created. Without the
  flag an unknown name is still `400`, so a typo cannot silently create a link.
- **CORS for public media.** `CORS_ORIGINS` (comma-separated, `*` for any
  origin) adds `Access-Control-Allow-Origin`, `Vary: Origin` and
  `Access-Control-Expose-Headers` (`ETag`, `Last-Modified`, `Content-Length`,
  `Content-Range`, `Content-Type`) and answers `OPTIONS` preflights with `204`,
  `Access-Control-Allow-Methods: GET, HEAD, OPTIONS`, `Max-Age: 600` and the
  requested headers filtered to an allowlist. A browser canvas or `fetch()` on
  another origin can finally read a public link.
- **`ALLOW_EMBED=true`** drops `X-Frame-Options` and the CSP `sandbox` for
  public media only, so a kiosk page or a dashboard can frame `/{name}`.
  `/admin` and `/api/*` stay unframable whatever this flag says.
- **URL aliases.** `/{name}.jpg`, `/{name}.png`, `/{name}/latest` and
  combinations of the two resolve to `/{name}`, for clients that insist on a
  file extension. Only extensions from the supported media list are aliases, so
  `/manifest.json`, `/favicon.ico`, `/robots.txt` and `/sw.js` keep answering
  `404`. The stored extension still decides `Content-Type` and
  `Content-Disposition`, never the alias.
- **Per-link access counters.** `stats` in the link object reports requests,
  bytes and the last hit since the process started, in memory only: no visitor
  identity, no storage, no cost after a restart. `304` and `HEAD` count as a hit
  with zero bytes; refused requests are not counted.
- **Admin panel:** a per-link *Versions* dialog lists archived versions
  (open / restore / delete), playlist items (open / remove), rotation settings
  and the access counters. The upload menu gained *Add to playlist*, and a card
  shows `v5 · 2 in playlist · rotating · 42 hits` only when the link uses those
  features.

### Changed

- `PATCH /api/link/{name}` with `newLinkName` moves `data/history/{name}/` and
  `data/items/{name}/` along with the media, and rolls the renames back if the
  metadata save fails. `DELETE /api/link/{name}` removes both directories and
  the link's counters.
- `data/items/` is created at startup, `data/history/` only when history is
  enabled. Both are also created on demand, so a failure to create them is a
  warning and not a reason to refuse to start.
- The service worker cache is bumped to `lanpaper-static-v5` so clients pick up
  the new panel assets.

### Security

- Publish keys are compared as SHA-256 digests in constant time, are never
  written to `config.json` and appear in logs only as an 8-hex-character
  fingerprint. A wrong key shares the brute-force budget with admin logins
  (10 failures per client per 15 minutes, then `429` with `Retry-After`), and
  the lockout is not an oracle: the right key is refused while it lasts. On a
  server without `PUBLISH_KEYS` a stray `X-Api-Key` header is ignored entirely
  and cannot lock anybody out.
- `CORS_ORIGINS` entries are parsed as URLs: a scheme of `http`/`https`, no path,
  no credentials and no wildcard subdomains. An origin that is not listed gets
  no CORS headers at all, and `OPTIONS` keeps answering `405` until CORS is
  configured, so the default deployment behaves exactly as before.
- An unusable `?v=` or `?i=` selector is a `404` instead of a silent fallback to
  other bytes, and the access check of the link always runs before any selector
  is resolved, so an alias or a version cannot bypass `token`, `local` or `auth`.
- Archived versions and playlist items are stored under validated link names and
  validated extensions only, in the same `data/` tree as the live media: nothing
  new is reachable from the static web root.

### Performance

- Archiving is a **rename** of the backup that an upload already created, so a
  replacement costs no extra copy and no extra disk read.
- Rotation and version selection are pure arithmetic on data that is already in
  memory; a request for `/{name}` does the same single `ServeContent` call as
  before, and media still uses `sendfile` (the stats counter wraps the response
  writer with a `ReadFrom` delegate).
- Playlist appends skip thumbnail generation, and the item cap is checked before
  any media is downloaded or decoded.
- The history budget runs in the existing prune worker instead of adding a
  timer, and the byte counter is a single atomic.

### Production readiness

- **A panicking handler costs one request, not the process.** A recovery layer
  between the gzip middleware and the router logs the method, the path and the
  stack, and answers a clean `500` when the response has not started yet.
  Nothing from the panic reaches the client, and the query string is never
  logged because token links carry their secret there. `http.ErrAbortHandler`
  is re-raised untouched, so a deliberately abandoned response still behaves
  the way `net/http` documents. The two background goroutines nobody restarts
  (the prune worker and the rate-limit cleaner) recover as well.
- **Optional built-in TLS.** `TLS_CERT_FILE` + `TLS_KEY_FILE` serve HTTPS from
  the process itself with a TLS 1.2 floor; Go's current cipher suite and curve
  defaults apply, and HTTP/2 is negotiated automatically. Setting only one of
  the two is a startup error: refusing to start beats silently serving admin
  credentials and token URLs in plaintext.
- **`/robots.txt`** answers `Disallow: /` instead of `404`, so crawlers stop
  walking mutable media URLs (and stop retrying a path that will never exist).
- **The probes reject write methods** with `405` instead of answering a `POST`
  to `/health` as if it were a `GET`.
- **Startup warnings** for `INSECURE_SKIP_VERIFY=true`, `CORS_ORIGINS=*` and an
  `ADMIN_PASS` shorter than 12 characters, so an internet-facing mistake is
  visible in the log on day one.
- **Package documentation** for `main`, `config`, `storage`, `handlers`,
  `middleware` and `utils`, spelling out the invariants each package relies on
  (copy-on-write snapshots, lock ordering, transparent response writers, no
  global reads on the request path).
- **Licence hygiene:** every first-party source file carries an
  `SPDX-License-Identifier: MIT` header, and
  [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists all bundled
  components (BSD-3-Clause, MIT, SIL OFL 1.1 — no copyleft) with the texts a
  redistribution must reproduce.
- **Release automation:** pushing a version tag runs the full test matrix,
  publishes `linux/amd64` + `linux/arm64` images under the semver tags and
  creates the GitHub release, after checking that the tag matches `VERSION`.
- **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)** documents the production
  topology, a hardened systemd unit, log lines worth alerting on, capacity
  planning, backups and a pre-launch checklist.

## [0.11.0] – 2026-09-29

### Changed

- **New admin panel design.** An image-first gallery look: large 16:9
  previews in framed tiles, a sticky glass toolbar, rounded pill controls and
  a sunset gradient accent, with matching light and dark themes.
- **New app icon, favicon and logo**: a sunset between two peaks with signal
  arcs. SVG favicon and logo; PNG icons at 192 and 512 px, a maskable 512 px
  icon and a 180 px Apple touch icon.
- **Fonts:** Manrope for the interface (Latin and Cyrillic) and Unbounded for
  link IDs, as WOFF2 subsets with their OFL licences: 48 KB instead of 528 KB
  of TTF. Rubik and the Disket Mono fonts, one of which was never used, are
  removed. The service worker now precaches 211 KB instead of 713 KB.
- **Mobile toolbar:** the search field has its own row; the result counter
  and the sort menu share the next row instead of squeezing into the search
  field.

### Added

- **Previews for icons and unusual aspect ratios.** Small images, and square
  images in formats with transparency (PNG, WebP, GIF), are treated as icons:
  they are shown at their own size on a blurred copy of themselves instead of
  being cropped and enlarged. Portrait, square and panoramic images are shown
  whole, and portrait videos are letterboxed. The server gallery uses the same
  rules.
- **gzip compression** for text responses of at least 1 KiB (HTML, CSS,
  JavaScript, JSON, SVG). The admin page downloads about three times less, and
  a 1,000-link API response shrinks from about 295 KB to 26 KB. Media, range
  requests and `HEAD` responses are never compressed, so media keeps the
  `sendfile` path.

### Performance

- **Uploads use far less memory.** Images are resized without a full-size
  intermediate buffer, and memory is returned to the system as soon as no
  image is being processed. The process drops back to about 10 MB right after
  an upload instead of staying at its peak. Peak memory, before → after:

  | Upload | Default | `COMPRESSION_SCALE=50` |
  | --- | --- | --- |
  | 4K JPEG | 65 → 23 MB | 179 → 31 MB |
  | 24 MP JPEG | 114 → 48 MB | 470 → 71 MB |
  | 36 MP JPEG | 144 → 65 MB | 689 → 99 MB |
  | Two 24 MP JPEGs at once | 218 → 86 MB | 932 → 132 MB |

  Uploads take 5–60 % longer; memory was the priority.
- **Browser caching.** Admin previews and `public`/`local` media are
  revalidated (`Cache-Control: private, no-cache` with `ETag` and
  `Last-Modified`) instead of downloaded again. The access check still runs
  on every request, before any `304`. A repeat visit to a 13-link panel
  transfers about 12 KB instead of 890 KB. `token` and `auth` media stays
  `no-store`.
- **Video previews play only while visible** (at least a quarter on screen,
  tab visible) and never with reduced motion. Offscreen videos are not
  downloaded: the first visit on a phone transfers about 106 KB instead of
  1.36 MB.

### Fixed

- The theme and view toggle icons animate again; the stylesheet targeted
  button IDs that did not exist.
- Long link names end with an ellipsis instead of being cut off.
- "Copy URL" falls back to the legacy clipboard method when the browser
  refuses `navigator.clipboard` (permission policy, unfocused page).
- Server gallery tiles no longer fade in before the file has loaded.

## [0.10.0] – 2026-09-28

### Security

- **Brute-force protection now works.** Before, the limit only changed the
  status of *wrong* guesses to 429, and a correct password was still accepted.
  An attacker could keep guessing, and admin-protected public links were an
  unthrottled password oracle. Now:
  - After 10 failed logins per client in 15 minutes, credentials are no longer
    evaluated until the window ends (`429` + `Retry-After`).
  - The admin API and `token`/`auth` links share the counter.
  - Requests without credentials are not counted.
- **Dependency CVE fixed.** `golang.org/x/image` updated to v0.46.0, which
  fixes CVE-2026-46603 / GO-2026-6222: excessive memory allocation in the
  VP8L (lossless WebP) decoder, reachable through uploads.
- Rate limits and the lockout group IPv6 clients by `/64`, so rotating
  addresses no longer escapes them. Every `429` carries `Retry-After`.
- More special-purpose ranges are blocked for URL downloads: IPv4-compatible
  IPv6, the whole `2001::/23` block, discard-only `100::/64`, site-local
  `fec0::/10` and the 6to4 relay anycast range.
- A 10 s `ReadHeaderTimeout` against slow-header clients.
- HSTS is sent on all responses to HTTPS requests, including public media.
- Unneeded `blob:` sources removed from the admin CSP (`media-src`,
  `worker-src`). Obsolete `X-Download-Options` header removed.
- Static assets are opened through `os.Root` with a check against file swaps
  between `Lstat` and `Open`.
- Browser exports no longer contain access tokens.
- Container:
  - The unprivileged user is pinned to uid 100 / gid 101 (unchanged values).
  - Application files are no longer writable by the service.
  - `-trimpath` build.
  - The Compose example drops all capabilities and sets `no-new-privileges`.
- CI:
  - Least-privilege `GITHUB_TOKEN`.
  - Actions pinned to commit SHAs.
  - `govulncheck`, `go mod verify` and a gofmt check.
  - Dependabot for Go modules, Actions and Docker images.
- Docs: the Caddy reverse-proxy example now overwrites `X-Real-IP`. Before,
  clients could spoof it and appear to be on the LAN.

### Fixed

- **Graceful shutdown.** The process used to exit as soon as shutdown began,
  cutting off running uploads. It now waits up to 30 s for in-flight requests.
- **Slow uploads.** Large uploads over slow connections were aborted by the
  30 s read timeout. After authentication, uploads now get a deadline sized to
  the maximum upload, and preview regeneration a 30-minute deadline.
- **Durability.** Metadata and media are flushed (`fsync`) before the atomic
  rename, and the metadata directory is synced, so a power loss cannot leave
  a truncated file.
- **Browser JPEG pre-processing:**
  - It used to cap JPEG uploads at 1920×1080. 4K images uploaded through the
    panel were silently downscaled, unlike URL or gallery uploads, and with
    `COMPRESSION_SCALE` < 100 they were scaled twice.
  - Dimensions are now always left to the server.
  - Pre-processing is skipped when the settings can't be loaded (so lossless
    mode is never bypassed) and for images too large for a browser canvas.
- **Copy URL** copied a stale URL after the access level changed or the token
  was rotated.
- **Mobile/tablet layout:** on token links and with long link names, the card
  text and token buttons overflowed the card.
- **Server error messages** from the API were never translated, because of
  the trailing newline in plain-text errors.
- **Create button:** its icon disappeared once translations loaded.
- **Gallery picker** shows videos (MP4/WebM) as video thumbnails instead of
  broken images. Confirming the picker now restores focus and ARIA state.
- The access-level `<label>` was not associated with its `<select>` for link
  names starting with a digit.
- The "Create new link" PWA shortcut (`/admin?action=create`) now focuses the
  input.
- Searching for a file type (e.g. `png`, `.mp4`) finds matching links.
- The configured `EXTERNAL_IMAGE_DIR` is created at startup instead of the
  hard-coded default path.
- The Docker `HEALTHCHECK` honours a custom `PORT`.

### Changed

- Go 1.26 or newer is required to build (Go 1.25 is end of life). The Docker
  build uses Go 1.27.
- Invalid numeric or boolean environment variables are logged instead of
  ignored silently.
- Admin thumbnails are encoded at a fixed WebP quality of 80. They are
  smaller in lossless mode, and stored media is unaffected.
- The gallery listing walks the directory once inside an `os.Root`, instead
  of opening a new root for every file.
- Code cleanup:
  - duplicated helpers merged: credential checks, resize, access defaults,
    static file opening;
  - Go modernizations applied with `go fix`;
  - unused i18n keys and dead frontend code removed.

### Documentation

- README, SECURITY.md and docs/API.md rewritten to match the code. This
  includes the bind-mount permissions, the lockout and the full endpoint
  reference.
- The outdated `docs/security.md` was merged into SECURITY.md. Among other
  things, it wrongly claimed that missing credentials disable authentication.
- Historical audit notes (`AUDIT.md`, `IMPROVEMENTS.md`, `UI_IMPROVEMENTS.md`)
  were replaced by this changelog. ROADMAP.md now lists only open items.

## [0.9.9] – 2026-09-27

A security-hardening series (PRs #16–#21).

- **Access and authentication.**
  - Per-link access levels (`public`, `local`, `token`, `auth`) with token
    rotation.
  - Missing admin credentials fail closed (503).
  - `DISABLE_AUTH` added as an explicit opt-out.
- **Media isolation.**
  - Media and thumbnails moved from `static/images/` to `data/media/` and
    `data/previews/` (automatic migration).
  - `/static/` serves an allowlist only, and previews are admin-only.
- **Downloads.** SSRF-safe URL downloads: every DNS answer and redirect is
  checked, the IP is pinned even through HTTP, HTTPS and SOCKS5 proxies, and
  downloads are streamed to bounded temporary files.
- **Uploads.** Content-based type detection, full decoding before
  publication, pixel and memory budgets, a streaming pure-Go WebP decoder, and
  MP4 files with any `ftyp` brand accepted.
- **Storage.** Atomic, copy-on-write metadata store with per-link locks and
  rollback. Corrupt metadata stops startup.
- **Browser protection.** CSRF protection, strict CSP and security headers,
  and a service worker limited to static assets.
- **Admin UI.**
  - Resilient initialisation on old browsers and plain-HTTP LAN access.
  - Pinning, inline rename, drag-and-drop link creation.
  - Refreshed design and PWA installability.

## [0.9.7] – 2026-02-28

See the [GitHub release](https://github.com/zoixc/lanpaper/releases/tag/0.9.7).
