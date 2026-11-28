# Product Requirements Document: My Seat (v1.1)

**Date:** 2026-11-28 (Updated after Gate 0 & Pre-Build Testing)

**Status:** Locked Architecture — **Path A-Hybrid** (Ready for OCI Guardrails & Build)

**Target Device:** OnePlus 15R (Android 16 / OxygenOS 16, API 36)

**Deliverable:** Thin Android APK (Kotlin/Compose + WebView BMS Discovery) + ₹0 Go Cloud Backend on Oracle Cloud Hyderabad (`VM.Standard.E2.1.Micro`)

**Platforms Monitored:** BookMyShow (Non-negotiable), District (Required)

**Budget:** Strictly ₹0/month (Zero tolerance for even ₹1 in cloud charges)

## 1. Objective & Scope

**My Seat** is a personal, phone-first Android application designed to catch movie seat releases—both last-minute blocked/VIP drops and random cancellations—across **BookMyShow** and **District** before showtime. It monitors **10+ movie showtimes simultaneously** across multiple movies, theaters, and cities, delivering instant notifications so you can jump straight into booking before the seats disappear.

### In Scope

* Movies only, strictly across **BookMyShow** and **District**.

* Watching **10+ concurrent showtimes** across any combination of movies, theaters, dates, and cities.

* Near-zero phone battery drain via a ₹0 **Go** cloud backend running on an Oracle Cloud Hyderabad Always Free `VM.Standard.E2.1.Micro`, performing **all 24/7 seat polling** (BookMyShow seat layouts + all District discovery and seat polling), rule evaluation, and instant FCM push alerts—while leaving your Oracle Ampere ARM pool completely untouched for AI agents.

* Lightweight **phone-side `WebView` BMS discovery** inside the thin Kotlin/Compose Android APK (used only while browsing or sharing BookMyShow links, keeping Go as the single parser/brain and bypassing Oracle's Cloudflare `1020` block on `in.bookmyshow.com`).

* Complete, polished app experience engineered for long-term maintainability.

### Out of Scope (Non-Goals)

* Non-movie events (concerts, sports, stand-up) and other ticketing platforms.

* Automatic ticket purchasing, cart holding, or checkout automation.

* Historical drop analytics or theater release-pattern logs.

* Group or multi-user notifications for v1 (alerts go strictly to your phone).

## 2. Non-Negotiable Success Criteria (Dealbreakers)

The product fails if any of the following occur:

1. **Missed drops from OS sleep/kills:** Android Doze, OxygenOS background restrictions, or Linux OOM kills on the 1 GB VM must never silently halt monitoring.

2. **High-friction setup:** Adding 10+ showtimes across multiple theaters must take seconds via bulk selection or direct app sharing.

3. **False alarms:** Notifications must never fire for unavailable seats, non-adjacent seats separated by aisles/gangways, unknown seat statuses, or already-alerted blocks.

4. **Excessive battery drain:** Continuous monitoring must stay offloaded from the phone during cloud operation.

5. **Any cloud spend:** Total monthly infrastructure cost must remain strictly **₹0** on your Oracle Cloud Pay-As-You-Go (PAYG) account.

## 3. Core User Flows & Functional Requirements

### 3.1 Adding Watches (Dual Ingestion)

Because the BookMyShow and District Android apps do not expose copyable URLs for individual showtimes, watches can be added in two frictionless ways:

1. **In-App Browse & Bulk Multi-Select (Primary for 10+ shows):**

   * Defaults to a configurable **Home City**, with an inline city switcher allowing simultaneous watches across multiple cities.

   * Browse or search movies on BookMyShow and District, select a date, and view all theaters and showtimes. (District loads directly via the Go backend; BookMyShow loads over the phone's IP via an in-app `WebView` relay and sends raw data to Go.)

   * **Multi-select multiple showtimes across multiple theaters** in one pass and save them together with a single tap, automatically inheriting default seat rules (with optional per-show overrides before saving).

2. **Direct App Share (`ACTION_SEND`):**

   * Tap **Share** on a movie or theater page inside the BookMyShow or District app and select **My Seat**.

   * My Seat resolves the shared link (via Go for District; via on-device `WebView` + Go parser for BookMyShow) straight into that movie or theater's date and showtime multi-select picker, skipping search.

### 3.2 Watch Organization & Lifecycle

* **Collapsible Movie Grouping:** Watches are grouped under collapsible **Movie Cards** on the home screen (e.g., *Movie Title — 6 active shows*).

  * Each Movie Card includes a single **"Got tickets — stop all watches for this movie"** button.

  * Expanding a Movie Card displays individual theater/showtime rows with live status (`Watching`, `Seats Open`, `Retrying`, `Failed`, `Paused`, `Ended`), current free seat summary, and last-checked timestamp.

* **Start & Auto-Stop:**

  * Watches can be created at any time prior to showtime (minutes or days ahead).

  * Every watch automatically stops monitoring and transitions to **Ended** at **exact showtime (**$T - 0$**)**.

* **Manual Refresh:**

  * Support **Check Now** on any individual showtime, per-movie group refresh, and pull-to-refresh for all active watches.

### 3.3 Seat Matching Rules

* **Trigger on Any Release:** Alert for *any* matching seat availability, including single random cancellations and large VIP/blocked releases.

* **Seat Count (**$N$**):** Configurable per outing (e.g., $1$ to $6+$ seats) to accommodate solo or group bookings.

* **Strict Side-by-Side Adjacency:** When $N > 1$, all seats in a matching block must be physically contiguous in the same row. Sold seats, aisles, column gaps, and gangways break contiguity.

* **Quality Filters (Strictly Two):**

  1. **Skip Front** $K$ **Rows:** Ignore the $K$ rows closest to the screen ($K \in [0, 10]$), normalized accurately regardless of each provider's internal row ordering.

  2. **Bestseller / Recommended Only:** Toggle to restrict matches to blocks containing provider-flagged bestseller/recommended seats.

* **Defaults + Per-Show Overrides:**

  * Save preferred global defaults (seat count, skip front rows, bestseller toggle) in Settings.

  * Automatically apply defaults to newly added watches while allowing quick overrides during creation or on any active watch.

### 3.4 Visual Seat Map & Watch Detail

* Tapping any showtime opens the **Watch Detail** view featuring:

  * **Interactive 2D Visual Seat Map:** Zoomable/pannable grid reconstructed from live seat layout data, clearly marking screen orientation, **matched blocks**, **other available seats**, **bestseller badges**, **unavailable/sold seats**, and **skipped front rows**.

  * **Text Summary Fallback:** Always displays a concise text summary above the map (e.g., `14 free · Match: Row H (11-12), Row J (5-6)`) and falls back gracefully to text-only if a layout lacks complete coordinate geometry.

  * Quick controls: **Check Now**, **Edit Rules**, **Open in Provider App / Web**, and **Pause / Delete Watch**.

## 4. Notifications & Checkout Handoff

* **Notification Priority:** Standard Android high-importance notification (default sound and vibration; respects Do Not Disturb).

* **Lock-Screen Readability:** Clearly displays at a glance without unlocking:

  * **Title:** Movie Name

  * **Body:** Theater Name · Showtime *(plus matched row and seat summary, e.g., `2 together: Row H (12-13)`)*

* **Deduplication (Once Per New Block):**

  * Alert **once** when a new matching block opens.

  * Do not re-alert while that same block remains available on subsequent polls.

  * Alert again immediately if a *new* block opens elsewhere in the hall, or if a previously alerted block sells out and later reopens.

* **Tap Handoff:**

  * **BookMyShow (Direct to Seat Layout):** Opens the **BookMyShow** Android app (`com.bt.bms`) **directly onto the target show's seat layout screen** via `https://in.bookmyshow.com/seat-layout/{eventCode}/{venueCode}/{sessionId}/{dateCode}` (verified on OnePlus 15R); falls back to **My Seat's Watch Detail screen** if no handler resolves.

  * **District:** Because the District Android app routes `district.in` seat-layout URLs back to its home screen, tapping opens **My Seat's Watch Detail screen** directly—presenting the live visual seat map with one-tap **Open Web Seat Map in Chrome** (verified direct seat-map URL with `type=MOVIES`) and **Open District App** shortcuts.

* **Notification Quick Actions:** Exactly two buttons in the notification shade:

  1. **`Open`** — Executes the smart handoff above.

  2. **`Stop`** — Immediately stops monitoring that watch (moves it to a *Paused* state rather than permanently deleting it, so an accidental tap can be reversed in one tap inside the app).

* **Failure Notifications:**

  * Fire a dedicated **"Watching Failed"** alert only after **3–5 consecutive failures** (default: $4$ consecutive failures) so momentary network blips never spam you, while genuine outages, session expirations, or rate-limit blocks are surfaced promptly.

## 5. Polling Speed, Anti-Block Policy & Runtime Strategy

### 5.1 Adaptive Polling & Anti-Block Rate Budgeting

* **Target Detection Latency:** $< 10\text{ seconds}$ for District and priority BMS shows during the peak pre-show drop window, while respecting provider rate ceilings.

* **Adaptive Auto-Speedup:** Polling frequency automatically accelerates as each show approaches exact showtime ($T - 0$):

| Time Remaining Until Showtime | Target Poll Interval |
| :--- | :--- |
| $\le 45\text{ min}$ (Prime drop window) | $8\text{--}10\text{ s}$ (District & up to 2–3 priority BMS shows; larger BMS batches share the safe IP budget) |
| $45\text{ min} \text{ to } 3\text{ h}$ | $30\text{--}60\text{ s}$ |
| $3\text{ h} \text{ to } 12\text{ h}$ | $5\text{ min}$ |
| $> 12\text{ h}$ | $15\text{ min}$ |

* **Anti-Block Policy (Hard BMS Rate Budget + Uniform Slowdown):**

  * Stagger all active watches with random jitter and cap concurrent outbound requests per provider so traffic never spikes in synchronized bursts.

  * **Verified BMS IP Rate Ceiling:** Gate 0 stress testing proved `services-in.bookmyshow.com` enforces a hard **~250 requests / ~5-minute** ceiling followed by a **1-hour (`3600 s`) IP-wide `429` cooldown**, while `15 req/min` ran cleanly with zero errors. The Go scheduler enforces a **global BMS token bucket ($\le 18\text{ req/min}$)** so 10 concurrent BMS shows cycle safely (~$33\text{ s}$ average, or $10\text{ s}$ for 2–3 priority shows) without triggering an hour-long lockout.

  * **District Full Seat Polling:** District handles rapid polling cleanly from Oracle ($150/150$ verified), and `select-seat` must always be polled directly because `areas[].sAvail` in showtime summaries can report `0` even while seats are open.

  * If unexpected rate limits (`429`) or WAF challenges (`403`) occur, the scheduler respects `Retry-After` headers and **automatically slows down all active watches for that provider uniformly** until clean responses stabilize.

* **Session & Cookie Flexibility:** Default to anonymous guest polling for low maintenance; support optional user-supplied session cookies or auth tokens in Settings if either provider later restricts anonymous seat endpoints.

### 5.2 Locked Architecture: Path A-Hybrid (Strict ₹0 Budget)

Empirical validation on `<ORACLE_VM_IP>`, home Wi-Fi (`<HOME_IP>`), and your connected OnePlus 15R (initial Gate 0 & pre-build validation) locked in **Path A-Hybrid** and ruled out pure on-device Path B (Akamai `403` hit `api.edition.in` on home IP, bare Android HTTP gets `403` on BMS discovery, and OxygenOS `com.oplus.athena` restricts background execution):

* **Go Cloud Backend (`backend-go/`) on Oracle Hyderabad:**
  * Runs 24/7 on one Always Free **`VM.Standard.E2.1.Micro`** ($1/8$ OCPU, $1\text{ GB}$ RAM + $1\text{ GB}$ swap, $45\text{--}50\text{ GB}$ boot volume) with zero impact on your Ampere ARM pool.
  * Executes **all background seat polling** (`services-in.bookmyshow.com` within the $\le 18\text{ req/min}$ budget + all District endpoints on `api.edition.in`), all parsing (including raw BMS discovery JSON relayed from the phone), rule matching, deduplication, and SQLite WAL persistence.
* **Push Delivery:** **Firebase Cloud Messaging (FCM)** Spark plan (₹0) sends high-priority data-only pushes directly to your OnePlus 15R.
* **Thin Android APK (`android-app/`, Kotlin + Jetpack Compose):**
  * Handles UI, Compose `@Preview` screens, interactive 2D seat map, FCM notifications, direct `SeatLayoutActivity` / Chrome handoffs, and lightweight **in-app `WebView` BMS discovery** (`discover/movies-<city>`, `showtimes/byevent`, `bookmy.show` resolution) over your phone's residential IP.
  * *(Optional Phase 2 safety valve)*: Temporary phone-side burst BMS polling only if Oracle ever incurs a 1-hour BMS `429`.
* **Oracle PAYG ₹0 Guardrails:** All resources strictly inside `ap-hyderabad-1` Always Free limits (max $2$ `E2.1.Micro`, max $200\text{ GB}$ combined block storage across all VMs, no paid add-ons), enforced via OCI Compartment Quota policies and a $\$1$ billing alert.

### 5.3 Maintainability & Diagnostics

* **Isolated Provider Packages:** BookMyShow and District discovery clients, seat-layout fetchers, and decoders live in clean, independent modules covered by captured payload fixture tests so API changes can be patched in minutes.

* **In-App Health & Diagnostics View:** Exposes backend connectivity status, current global throttle multiplier (e.g., $1.0\times$ normal vs. $2.5\times$ slowed), last HTTP status per provider, and unknown seat-status warnings.

## 6. Immediate Next Step

Gate 0 and pre-build device/load testing are **complete**. Proceed with:
1. Apply the **OCI Compartment Quota policy** and **$1 budget alert** in the Oracle Console.
2. Scaffold **`backend-go/`** first, with fixture tests against the four live payloads in `gate0-fixtures/`.
3. Scaffold **`android-app/`** with Compose `@Preview` screens, WebView BMS discovery relay, direct deep-link handoffs, and FCM notifications.