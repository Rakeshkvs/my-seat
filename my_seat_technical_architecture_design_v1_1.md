# Technical Architecture & Design: My Seat (v1.1)

**Date:** 2026-11-28 (Updated after Gate 0 & Pre-Build Testing)

**Status:** Locked Architecture — **Path A-Hybrid** (Ready for Scaffolding)

**Target Device:** OnePlus 15R (Android 16 / OxygenOS 16, API 36; app `minSdk 29`, `compileSdk 35`, `targetSdk 35`)

**Runtime Strategy:** **Path A-Hybrid (Locked)** — Go Cloud Backend on Oracle Cloud Hyderabad (`VM.Standard.E2.1.Micro`, `<ORACLE_VM_IP>`) handles all 24/7 polling & parsing + Thin Kotlin/Compose Android APK handles UI, 2D map, direct handoff, and `WebView` BMS discovery relay

**Budget:** Strictly ₹0/month

## 1. Locked System Topology: Path A-Hybrid ("Go Brain + Dumb-Fetcher")

Empirical testing across Oracle (`<ORACLE_VM_IP>`), home Wi-Fi (`<HOME_IP>`), and your connected OnePlus 15R (initial Gate 0 & pre-build load validation) ruled out both pure server-only scraping (`in.bookmyshow.com` returns Cloudflare `1020` `403` to Oracle) and pure on-device polling (`api.edition.in` threw Akamai `403` on home IP, bare Android HTTP gets `403` on BMS discovery, and OxygenOS `com.oplus.athena` restricts background services):

* **Go Cloud Backend (`backend-go/`)** runs 24/7 on Oracle Hyderabad (`<ORACLE_VM_IP>`) and owns **all background seat polling** (`services-in.bookmyshow.com` + all District endpoints), **all provider parsing & rule logic** (including parsing raw BMS discovery payloads relayed from the phone), SQLite WAL persistence, and FCM pushes.
* **Thin Kotlin/Compose APK (`android-app/`)** contains **zero BMS/District scraping or layout parsing**. For BMS Browse/Bulk-Add/Share only, a lightweight in-app **`WebView`** fetches `in.bookmyshow.com` JSON/HTML over the phone's IP and forwards raw bytes to Go (`Dumb-Fetcher` pattern).
* **Path B (Pure On-Device)** is **Superseded** by Path A-Hybrid (retaining only optional temporary phone-side BMS burst polling as a future Phase 2 safety valve if Oracle ever hits a 1-hour BMS `429`).

### 1.1 Path A-Hybrid: Go Backend + Thin Kotlin APK

```text
my-seat/
├── backend-go/                 # Single static Linux amd64 binary (~30–50 MB RAM)
│   ├── cmd/server/main.go      # Entry point, config, graceful shutdown
│   ├── internal/
│   │   ├── model/              # Watch, TrackedShow, SeatRules, NormalizedSeatMap, API DTOs
│   │   ├── provider/
│   │   │   ├── bms/            # client.go (doTrans seat poll), parser.go (strData + raw discovery), share.go + *_test.go
│   │   │   └── district/       # client.go (api.edition.in), parser.go (colAreas + v3/movie + SSR), share.go, catalog.go + *_test.go
│   │   ├── engine/             # rules.go, differ.go, scheduler.go, throttle.go (BMS token bucket + uniform backoff)
│   │   ├── store/              # SQLite (WAL mode) + latest NormalizedSeatMap cache
│   │   ├── push/               # Firebase Admin SDK (data-only high-priority FCM)
│   │   └── api/                # REST router (Bearer token auth + BMS raw-discovery parse endpoints)
│   └── testdata/               # Captured BMS & District fixtures (copied from gate0-fixtures/)
│
└── android-app/                # Thin Kotlin + Jetpack Compose APK (Zero seat/catalog parsing)
    ├── data/                   # BackendApiClient (OkHttp + kotlinx-serialization), BmsWebViewRelay, SettingsStore
    ├── fcm/                    # SeatMessagingService, NotificationActionsReceiver, HandoffRouter
    └── ui/                     # HomeScreen (Movie Cards), AddWatchScreen, SeatMapDetailScreen, SettingsScreen + @Previews
```

#### Why Go Fits `VM.Standard.E2.1.Micro` ($1/8$ OCPU, $1\text{ GB}$ RAM + $1\text{ GB}$ Swap)

| Factor | Go Binary | Impact on Your Setup |
| :--- | :--- | :--- |
| **Memory Footprint** | ~$30\text{--}50\text{ MB}$ RSS | Leaves $> 650\text{ MB}$ free RAM (+ $1\text{ GB}$ swap enabled on `<ORACLE_VM_IP>`) alongside Ubuntu + Caddy; eliminates Linux OOM-killer risk. |
| **Startup & CPU** | Millisecond boot, native goroutines | Zero JVM warmup stalls on $1/8$ OCPU; effortlessly handles bursty seat-map reads. |
| **Deployment** | `GOOS=linux GOARCH=amd64 go build` | Copy one self-contained binary to the VM and restart `systemd`; no runtime to install or patch on the server. |
| **Maintenance** | Simple syntax, ~2s builds, stdlib HTTP | Fast to patch and test against JSON fixtures when BMS or District tweaks a field. |

#### ₹0 Oracle Cloud Infrastructure Stack (`ap-hyderabad-1`)

| Layer | Component | Cost | Notes & Zero-Rupee Guardrails |
| :--- | :--- | :--- | :--- |
| **Compute** | 1× `VM.Standard.E2.1.Micro` ($1/8$ OCPU, $1\text{ GB}$ RAM) | ₹0 | Running at `<ORACLE_VM_IP>` with `1 GB` `/swapfile` persisted in `/etc/fstab`. Leaves Ampere ARM pool 100% free for other workloads. |
| **Storage** | $45\text{--}50\text{ GB}$ Always Free Boot Volume (10 VPUs/GB Balanced) | ₹0 | Leaves $\sim 150\text{ GB}$ of your $200\text{ GB}$ Always Free storage cap for your ARM VM. Verify **Always Free** badge. |
| **HTTPS & Auth** | Caddy (auto-TLS) + free `duckdns.org` subdomain + static Bearer Token | ₹0 | Zero domain cost, automatic Let's Encrypt certs, standard VCN + Internet Gateway (free). |
| **Database** | SQLite (single file, WAL mode) via pure-Go driver (`modernc.org/sqlite`) | ₹0 | Pure Go driver keeps cross-compilation (`CGO_ENABLED=0`) effortless from Windows. |
| **Push Delivery** | Firebase Cloud Messaging (FCM Spark Plan) | ₹0 | Instant wake-up delivery with near-zero phone battery usage (`com.google.android.gms` verified active). |

```text
[OnePlus 15R APK] ──HTTPS (REST + Bearer Token)──▶ [Caddy] ──▶ [Go Server + SQLite WAL]
   │    ▲                                                               │  ▲
   │    └──FCM High-Priority Data Push── [Firebase] ◀───────────────────┘  │ internal/provider
   │                                                                       ▼
   └──WebView (BMS Discovery Only, raw JSON──▶ Go)        [BMS doTrans.aspx (<=18 req/m) + District api.edition.in]
```

*(Contingency note: Path B pure on-device Kotlin polling is superseded and not built for v1. Keeping BMS `doTrans` parsing isolated behind a clean module leaves an easy escape hatch only if BMS later blocks Oracle on `services-in.bookmyshow.com`.)*

## 2. Provider Contracts, Seat Model & Anti-Block Engine

All timestamps are stored internally as UTC epoch milliseconds; showtime parsing and UI rendering explicitly use `Asia/Kolkata` (IST) rather than host OS timezones.

### 2.1 Verified Provider Contracts

#### BookMyShow (Go Poller on `services-in` + APK `WebView` Discovery on `in.bookmyshow.com`)

* **Host Split Verified:**
  * `services-in.bookmyshow.com/doTrans.aspx` returns `200 OK` from Oracle (`<ORACLE_VM_IP>`) with `okhttp/4.12.0` or `Go-http-client/2.0` (`User-Agent: okhttp/4.12.0` + cookie jar recommended to persist `__cf_bm` / `_cfuvid`).
  * `in.bookmyshow.com` returns Cloudflare `1020` (`403`) to Oracle and bare Android HTTP clients (`curl`), **but returns `200 OK` inside Chromium/`WebView` on your phone**. Therefore, all `in.bookmyshow.com` discovery and share resolution runs inside a lightweight `WebView` in `:android-app`, forwarding raw JSON/HTML responses to Go for parsing.
* **Seat Layout Poll (Go):** `POST https://services-in.bookmyshow.com/doTrans.aspx` (`multipart/form-data`) with `strAppCode=MOBAND2`, `lngTransactionIdentifier=0`, `strCommand=GETSEATLAYOUT`, `strVenueCode`, `strParam1=<sessionId>`, `strParam2=WEB`, `strParam5=Y` (other `strParam*` empty), and `strFormat=json`. Confirmed via BMS client inspection (`SeatLayoutRepositoryImpl` / `SeatLayoutUseCaseImpl`) that no lighter seat-availability command exists (`data-in.bookmyshow.com` requires an internal `t` token; `sa-in` is `403`/`404`).
* **City Movie Catalogue (APK `WebView` $\rightarrow$ Go Parser):**
  * Fetch regions once/cached via `GET https://in.bookmyshow.com/api/explore/v1/discover/regions` (e.g. `hyderabad` $\rightarrow$ `RegionCode: HYD`, `RegionSlug: hyderabad`).
  * Fetch running movies via `GET https://in.bookmyshow.com/api/explore/v1/discover/movies-{regionSlug}` (paginating with `?scrollId=<id>&pageId=2,3...`) with headers `x-app-code: MOBAND2`, `x-bms-id: <uuid>`, `x-platform: WEB` (verified 41 Hyderabad movies across 3 pages; each card carries `analytics.event_code`, `analytics.title`, `analytics.language`, `analytics.genre`, `image.url`, `ctaUrl`).
* **Showtimes & Share Resolution (APK `WebView` $\rightarrow$ Go Parser):**
  * `https://bookmy.show/<code>` resolves via `WebView` redirect/HTML to the canonical `in.bookmyshow.com` URL (note bare `HEAD` can hit Branch `intent://` redirects—loading in `WebView` or parsing canonical path resolves cleanly).
  * Film showtimes load via `GET https://in.bookmyshow.com/api/v3/mobile/showtimes/byevent?eventCode=<eventCode>&dateCode=<dateCode>&regionCode=<regionCode>` (verified `ShowDetails[0].Venues[].ShowTimes[]` with `SessionId`, `ShowTime`, `ShowDateCode`).
  * Direct seat-layout links load metadata via `GET https://in.bookmyshow.com/api/movies-data/seatlayout/v1/primary?eventCode=<eventCode>&dateCode=<dateCode>&regionCode=<regionCode>&venueCode=<venueCode>` without appending `sessionId`/`sid` (which causes Cloudflare `403`).
* **Seat Decoding (Live Fixture Edge Cases):** Split `strData` on `||` into area headers and `|`-delimited rows. Ignore trailing empty `:` rows and **do not increment `screenRowIndex` on blank gangway spacer rows** (e.g. `6:-` / `16:-` where all tokens are `0` status). Parse tokens (`areaId + statusDigit + opaqueSeatNumber + "+" + displayedSeatNumber`) where status `1` = free, `4` = free + bestseller, `0` = gangway (breaks adjacency), and `2`/`3`/`7`/`8`/`9` or unknown digits = unavailable. Real seating rows arrive back-of-hall first (`SEMI RECLINERS A` $\rightarrow$ `GOLD B..T`, verified against BMS app UI); assign `screenRowIndex = realRowCount - 1 - realRowIdx`, and physical adjacency is consecutive token index.

#### District (Go Backend on `api.edition.in` + Guest Token)

* **Verified Host & Auth Headers:** All District API endpoints live on **`https://api.edition.in`** (not `www.district.in/gw/...`). Every request requires headers: `api_source: district`, `x-app-type: ed_web`, `x-city-id: <cityId>` (`12` for Hyderabad), and **`x-guest-token: <epochMs>_<rand>_<hex>`** (without `x-guest-token`, returns `401 Access token not found`). Cookie jar seeded from `GET https://www.district.in/` + `User-Agent: okhttp/4.12.0` passed **150/150** requests from Oracle (`<ORACLE_VM_IP>`).
* **City Catalogue & Discovery (Go):**
  * City IDs: `GET https://api.edition.in/gw/consumer/movies/v3/cities` (`data.cities[]` $\rightarrow$ `id`, `name`, `value` slug).
  * Currently showing movies: `GET https://api.edition.in/gw/consumer/movies/v3/movies?city=<CityName>` (`data.movies[]` / `data.groupedMovies[]` providing `id`, **`frmtId`**, `contentId`, `name`, `lang`, `scrnFmt`).
  * Film showtimes JSON (primary, no HTML scraping needed): `GET https://api.edition.in/gw/consumer/movies/v3/movie?meta=1&reqData=1&city=<CityName>&movieCode=<frmtId>&date=YYYY-MM-DD` (returns `meta.cinemas`, `data.sessionDates[]`, `pageData.sessions` keyed by cinema ID with `sid`, `cid`, `pid`, `mid`, `fid`, `showTime`, `encSessionId`).
  * Share resolution fallback (`ACTION_SEND`): Film (`...-in-<city>-MV<contentId>`) and cinema (`...-CD<cinemaId>`) URLs embed `movieSessions` inside `__NEXT_DATA__` (must include `-in-<city>` in film URLs for SSR sessions; reject `seat-layout` URLs with a clear error).
* **Seat Layout Poll (Go):** `POST https://api.edition.in/gw/consumer/movies/v1/select-seat?version=3&site_id=1&channel=web&child_site_id=1&platform=district` with headers `content-type: application/json; charset=utf-8`, `api_source: district`, `x-app-type: ed_web`, `x-city-id: <cityId>`, `x-guest-token: <token>`, `paytmCinemaId: <cid>`. Verified JSON body mapping: `cinemaId = session.cid`, `sessionId = session.sid`, `providerId = session.pid`, **`moviecode = session.mid`**, `movieFormatCode = session.fid`, `contentId = String(contentId)`, `screenOnTop = true`, `cityKey = citySlug`, `sessionDate = YYYY-MM-DD`, `fetchSessions = true`, `config: { socialDistancing: 1 }`.
  * **Never skip `select-seat` based on `areas[].sAvail`:** Live fixture `1041684` reported `sAvail = 0/12` in `RECLINER` while `select-seat` contained **5/12 free seats**.
* **Seat Decoding (Live Fixture + Live Chrome Visual Verification):** Traverse `seatLayout.colAreas.objArea[].objRow[].objSeat[]`. `SeatStatus == "0"` is free, `"1"` is sold, `highlightSeat == "bestSeat"` flags bestsellers; any other value is unavailable and flagged as an unknown status warning. Propagate non-free status across couple-seat pairs (`groupedPosition`). Both `objArea[]` (`AreaNum` descending: `RECLINER` $\rightarrow$ `BALCONY` $\rightarrow$ `LOUNGER` $\rightarrow$ `DRESS CIRCLE` $\rightarrow$ `LOWER CLASS`) and `objRow[]` (`A..P`, `A..E`) arrive **back-of-hall first** (`SCREEN THIS WAY` verified visually at the bottom below `LOWER CLASS E`). Reverse the flattened non-blank rows so `screenRowIndex = 0` is closest to the screen; treat `GridRowId` jumps (`> 1`) as visual aisle gaps without incrementing `screenRowIndex`. Missing grids (free-seating halls) return a parse error rather than a false empty hall.

> **Future-Proof Cookie Injection:** Both clients accept an optional user-supplied `Cookie` override stored in SQLite (editable from the app's Settings screen) in case either provider restricts anonymous access later.

### 2.2 Show-Level Polling Separation & Normalized Seat Map

To keep polling efficient and support instant 2D map loading without redundant upstream calls, the backend separates **show polling** from **watch rules**:

* **`TrackedShow`:** Unique per `(provider, sessionId)`. Owns the poll schedule, `consecutiveFailures`, and caches the latest serialized **`NormalizedSeatMap`** JSON in memory/SQLite. Tapping a notification loads the cached 2D seat map instantly without hitting BMS/District again (unless you explicitly tap **Check Now**).
* **`Watch`:** Links to a `TrackedShow` and stores `movieGroupKey`, `rules` (`minAdjacent`, `skipFrontRows`, `bestsellerOnly`), `status` (`ACTIVE`, `PAUSED`, `ENDED`), and `lastAlertedBlockKeys`.

```json
{
  "rows": [
    {
      "areaLabel": "GOLD",
      "rowLabel": "H",
      "screenRowIndex": 6,
      "price": 295.0,
      "cells": [
        { "columnIndex": 10, "displayNumber": "10", "state": "SOLD", "isBestseller": false },
        { "columnIndex": 11, "displayNumber": "11", "state": "FREE", "isBestseller": true },
        { "columnIndex": 12, "displayNumber": "12", "state": "FREE", "isBestseller": false }
      ]
    }
  ],
  "maxColumns": 24,
  "hasUnknownStatuses": false
}
```

* **Rule Evaluation (Zero False Alarms):**
  1. Exclude any row where `screenRowIndex < rules.skipFrontRows`.
  2. Scan each remaining row left-to-right; split contiguous runs whenever `state != FREE` or `columnIndex` skips by $> 1$.
  3. Keep runs where `len(run) >= rules.minAdjacent`.
  4. If `rules.bestsellerOnly == true`, keep runs where at least one seat has `isBestseller == true`.
* **Deduplication Key:** `"{areaLabel}|{rowLabel}|{firstSeat}-{lastSeat}"`. Alert fires **if and only if** `(currentBlockKeys - watch.lastAlertedBlockKeys)` is non-empty. Saving `currentBlockKeys` back ensures a block will not re-alert while open, but *will* re-alert if it sells out and reopens later.

### 2.3 Adaptive Scheduler, BMS Rate Budgeter & Uniform Anti-Block Throttle

A single Go ticker loop wakes every **2 seconds** to dispatch due `TrackedShow` items:

| Time Until Showtime | Base Interval | Behavior |
| :--- | :--- | :--- |
| $\le 0$ ($T - 0$) | Stopped | Transitions associated watches to `ENDED` immediately and stops polling. |
| $\le 45\text{ min}$ | $10\text{ s}$ | Peak drop window (District runs full speed; BMS gated by global token bucket below). |
| $45\text{ min} \text{ to } 3\text{ h}$ | $45\text{ s}$ | Pre-show ramp-up. |
| $3\text{ h} \text{ to } 12\text{ h}$ | $5\text{ min}$ | Day-of background monitoring. |
| $> 12\text{ h}$ | $15\text{ min}$ | Advance monitoring. |

#### Verified Anti-Block Safeguards

1. **Global BMS Token Bucket ($\le 18\text{ req/min}$):** Gate 0 stress testing proved `services-in.bookmyshow.com` enforces a hard **~250 requests / ~5-minute** ceiling followed by a **3600-second IP-wide `429` ban**, while `15 req/min` ran cleanly `45/45`. A dedicated BMS token bucket (`rate = 18/min`, `burst = 3`) caps all BMS polls across active shows:
   * With 1–3 BMS shows in the $\le 45\text{ min}$ window, each polls every ~10 s.
   * With 10 BMS shows simultaneously in the $\le 45\text{ min}$ window, shows cycle fairly in ~33 s (or user-flagged Priority shows stay faster while non-priority shows stretch slightly).
2. **Staggered Jitter, Cookie Persistence & Concurrency Caps:** Every computed interval receives $\pm 15\%$ random jitter. Buffered Go channel semaphores cap in-flight HTTP requests at **2 per provider** (max 3 total) with a 15-second request timeout and persistent `http.CookieJar` per provider (`__cf_bm`/`_cfuvid` reuse on BMS; guest session on District).
3. **Honor `Retry-After` + Global Uniform Slowdown (`UniformThrottleController`):** Each provider maintains a `throttleMultiplier` (default $1.0$) and optional `cooldownUntil` timestamp:
   * If BMS returns HTTP `429` with `Retry-After` (e.g. `3540`), set `cooldownUntil = now + retryAfter` instead of hammering into a sliding ban, surface `bmsCooldownUntil` in Diagnostics, and keep District running normally.
   * On transient `429`/`403` or repeated timeouts: multiplier steps up uniformly across *all* watches for that provider ($1.0\times \rightarrow 1.5\times \rightarrow 2.5\times \rightarrow 4.0\times \rightarrow 6.0\times$).
   * Recovery: After 10 consecutive minutes of clean `200` responses, the multiplier steps down one notch until back at $1.0\times$.
4. **Failure Notification Rule:** Transient blips (1–3 consecutive failures) retry with exponential backoff ($15\text{ s} \rightarrow 30\text{ s} \rightarrow 60\text{ s}$). On the **4th consecutive failure** (`consecutiveFailures == 4`), dispatch one **"Watching Failed"** push notification (suppressed from repeating until a `200` resets the counter).

## 3. FCM Push Pipeline, API & Android Compose App

### 3.1 Data-Only FCM Messages & Notification Quick Actions

The Go backend sends **high-priority data-only FCM messages** (`android.priority = high`, no top-level `notification` block) so `SeatMessagingService.onMessageReceived()` always executes on your OnePlus 15R even if the app was swiped away.

* **Lock-Screen Format (Channel: `seat_alerts`, High Importance, Default Sound/Vibration):**
  * **Title:** `{movieTitle}`
  * **Body:** `{venue} · {showTimeIst}\n{minAdjacent}+ open: {blockSummary}`
* **Tap & `Open` Action — Smart Handoff Router (Verified on OnePlus 15R):**
  * **BookMyShow (Direct to Seat Layout):** Fires `ACTION_VIEW` with **`https://in.bookmyshow.com/seat-layout/{eventCode}/{venueCode}/{sessionId}/{dateCode}`**, which opens the installed BookMyShow app (`com.bt.bms/com.bookmyshow.featureseatlayout.SeatLayoutActivity`) directly onto the target show's seat layout (visually verified); falls back to **My Seat's Watch Detail screen** if no handler resolves.
  * **District:** Because District's Android app intercepts `district.in` seat-layout links back to `HomeActivityV2`, tapping opens **My Seat's Watch Detail screen** directly—showing the cached 2D visual seat map immediately alongside one-tap **Open Web Seat Map in Chrome** (`https://www.district.in/movies/seat-layout/{frmtid}?encsessionid={encSessionId}&freeseating=false&fromsessions=true&type=MOVIES&contentid={contentId}`, uppercase `type=MOVIES` mandatory) and **Open District App** (`https://www.district.in/movies/...-MV{contentId}`) buttons (declaring `<queries><package android:name="com.android.chrome" /></queries>` in `AndroidManifest.xml` for API 35/36 package visibility).
* **`Stop` Quick Action:** Handled in the background by `NotificationActionsReceiver` (`goAsync()`), dismissing the notification and calling `PATCH /api/watches/{id}` with `status = PAUSED` so accidental taps remain undoable in one tap inside the app.

### 3.2 Backend REST API Surface (JSON Contract)

| Endpoint | Purpose |
| :--- | :--- |
| `POST /api/device/token` | Register/refresh the phone's FCM registration token. |
| `GET /api/state` | Fetch all active/paused/ended watches, provider health, `throttleMultiplier`, and BMS budget/cooldown status. |
| `GET /api/discover/movies?provider=district&city=` | Fetch currently showing District movies from `api.edition.in` for In-App Bulk Add. |
| `GET /api/discover/showtimes?provider=district&city=&movieId=&date=` | Fetch District theaters, dates, and showtimes (`v3/movie`) for a movie & date. |
| `POST /api/bms/parse-movies` | Accepts raw `discover/movies-<city>` JSON pages fetched by APK `WebView`; returns normalized movie list (keeps all BMS parsing in Go). |
| `POST /api/bms/parse-showtimes` | Accepts raw `showtimes/byevent` (or `seatlayout/v1/primary`) JSON fetched by APK `WebView`; returns normalized theaters & showtimes. |
| `POST /api/resolve-share` | Resolves a District share URL directly on Go, or parses a `WebView`-resolved BMS URL/HTML into movie + dates + showtimes. |
| `POST /api/watches/bulk` | Create multiple watches in one atomic transaction (from multi-select, including pre-resolved BMS show metadata). |
| `PATCH /api/watches/{id}` | Update per-show rules (`minAdjacent`, `skipFrontRows`, `bestsellerOnly`) or pause/resume. |
| `DELETE /api/watches/{id}` | Permanently delete a watch. |
| `POST /api/movies/{groupKey}/stop-all` | Powers **"Got tickets — stop all watches for this movie"** in one call. |
| `GET /api/watches/{id}/seatmap` | Return the cached latest `NormalizedSeatMap` immediately for fast Detail screen loads. |
| `POST /api/watches/{id}/check-now` | Trigger an immediate live upstream poll and return the refreshed `NormalizedSeatMap`. |
| `PUT /api/settings/cookies` | Optional manual cookie injection per provider if anonymous polling breaks. |

### 3.3 Android Compose Screens (`:android-app`)

Dependencies stay minimal: Compose BOM, `activity-compose`, `lifecycle-runtime-compose`, OkHttp, `kotlinx-serialization-json`, Firebase Messaging (no Room, Retrofit, or DI frameworks).

1. **Home Screen (Collapsible Movie Cards):**
   * Top bar: App title, backend health pill (`Oracle HYD · 1.0x`), Refresh All, and Settings icon.
   * Watches grouped by `(movieTitle, city)` into collapsible Material 3 cards with a single **"Got tickets — stop all"** button on each Movie Card header.
   * Expanded rows show provider chip (`BMS` / `District`), theater name, showtime (IST), rule summary (`2+ · skip 2`), free seat summary, status badge, and relative last-checked timestamp.
2. **Add Watch Screen (Dual Entry):**
   * **In-App Browse & Bulk Add:** City selector (defaults to Home City) $\rightarrow$ Provider toggle (`BMS` / `District`) $\rightarrow$ Searchable movie list (`WebView` $\rightarrow$ `/api/bms/parse-movies` for BMS; `/api/discover/movies` for District) $\rightarrow$ Date chips $\rightarrow$ Theater list with multi-select showtime chips $\rightarrow$ sticky `"Watch N shows"` bar with inline rule override controls pre-filled from Settings defaults.
   * **Share Sheet (`ACTION_SEND` `text/plain`):** Sharing from BookMyShow or District resolves (via `WebView` + `/api/bms/parse-showtimes` for BMS; `/api/resolve-share` for District) directly into the Date + Theater/Showtime multi-select step.
3. **Watch Detail Screen (Interactive 2D Visual Seat Map):**
   * Loads cached seat map immediately via `/api/watches/{id}/seatmap` (with a **Check Now** button for live refresh).
   * Top summary bar showing matched blocks in bold text + quick actions (**Check Now**, **Edit Rules**, **Open BMS / District App**, **Open in Chrome**, **Pause / Delete**).
   * Jetpack Compose `Canvas` wrapped in `detectTransformGestures` (pinch-to-zoom and pan), screen indicator bar at the bottom, and distinct colors for **Matched blocks**, **Other free seats**, **Bestsellers**, **Sold/Blocked**, and **Skipped front rows** (gracefully collapsing to text-only if geometry is missing).
4. **Settings & Diagnostics Screen:**
   * Default Rules (`minAdjacent`, `skipFrontRows`, `bestsellerOnly`), Home City selector, Backend URL & Bearer token config.
   * **Diagnostics Panel:** Backend ping/uptime, per-provider HTTP status history, active `throttleMultiplier`, live BMS token-bucket budget / cooldown timer, unknown seat-status alerts, and optional cookie override fields.

## 4. Gate 0 & Pre-Build Validation Status (Completed 2026-11-28)

All Gate 0 checks and device/load tests are complete (captured fixtures in `backend-go/testdata/`):

### Completed on VM & Device
* **VM Ready:** `VM.Standard.E2.1.Micro` running Ubuntu 24.04 at `<ORACLE_VM_IP>`, `45 GB` boot volume, **`1 GB` `/swapfile` enabled and persisted**.
* **Gate 0 & Load Verdict:** **Path A-Hybrid locked** — District (`api.edition.in`) passed `150/150` from Oracle; BMS `services-in.bookmyshow.com` passed `250/250` then hit a `3600 s` `429` at `251` (`15 req/min` ran `45/45` cleanly after recovery); `in.bookmyshow.com` discovery verified via Chromium/`WebView` on phone; direct `SeatLayoutActivity` (BMS) and Chrome `seat-layout` (`type=MOVIES`, District) deep links verified on OnePlus 15R.

### Remaining OCI ₹0 Guardrail Steps (Before Deploying to VM)
1. **Home region only:** Confirm top-right region reads **India South (Hyderabad)** (`ap-hyderabad-1`).
2. **Hard guardrails in Oracle Console:**
   * Create a **$1 monthly Budget** under *Billing & Cost Management $\rightarrow$ Budgets* alerting at $1\%$ actual and $1\%$ forecasted spend.
   * Add the tenancy allowlist **Compartment Quota Policy** capping compute to `2× E2.1.Micro` + existing `2 OCPU / 12 GB A1.Flex` and block storage to `200 GB`.
   * Check *Billing $\rightarrow$ Cost Analysis* 48 hours after deployment to confirm every line item reads `$0.00`.