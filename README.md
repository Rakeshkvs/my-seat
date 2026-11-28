# My Seat

Personal movie seat-release and new-showtime monitor for **BookMyShow** and **District**.

My Seat uses a **Path A-Hybrid** architecture: a lightweight 24/7 **Go** backend (designed to run at zero cost on an Always Free Oracle Cloud `VM.Standard.E2.1.Micro`) handles all seat-layout polling, seat-diffing, and push alerts, while a thin **Kotlin + Jetpack Compose** Android app provides an interactive 2D seat map, starred theaters, direct booking handoffs, and an in-app `WebView` relay for BookMyShow discovery.

## Key Features

- **24/7 Cloud Polling (Near-Zero Phone Battery Drain):** Go scheduler polls BookMyShow (`services-in.bookmyshow.com`) and District (`api.edition.in`) continuously using adaptive intervals (`10s` inside 45 minutes of showtime) and a global BMS token bucket (`<= 18 req/min`) with uniform `429`/`403` backoff.
- **Silent Baseline & Newly-Unblocked Seat Diff:** Captures an initial baseline silently so already-open seats do not spam on watch creation, then alerts only when **new** contiguous seat blocks open (respecting `minAdjacent`, `skipFrontRows`, and `bestsellerOnly` rules) or when a previously sold-out block reopens.
- **Thin Android App + WebView BMS Discovery:** Browse movies and showtimes or share (`ACTION_SEND`) links directly from BookMyShow or District. BookMyShow discovery payloads are fetched via an in-app `WebView` over the phone's IP and parsed server-side in Go.
- **Interactive 2D Seat Map:** Pinch-to-zoom and pan Jetpack Compose `Canvas` view showing screen orientation, matched seat blocks, other available seats, bestseller badges, sold seats, and skipped front rows.
- **District 24/7 New-Show Watches:** Monitor a specific District cinema + movie + date and receive an instant push notification when new showtimes are added.
- **Starred Theaters & Instant Checkout Handoff:** Pin favorite theaters to the top of showtime lists, receive high-priority data-only **FCM** notifications with `Open` / `Stop` quick actions, and jump straight to BookMyShow's seat layout or District's web/app view.

## Architecture

```text
[Android App (Kotlin/Compose)] ──HTTPS (REST + Bearer Token)──▶ [Caddy Auto-TLS] ──▶ [Go Server + SQLite WAL]
   │    ▲                                                                                 │  ▲
   │    └── High-Priority Data-Only FCM Push ── [Firebase Cloud Messaging] ◀──────────────┘  │ internal/provider
   │                                                                                         ▼
   └── In-App WebView (BMS Discovery Only ──▶ Go)                 [BMS doTrans.aspx + District api.edition.in]
```

### Directory Structure

```text
.
├── backend-go/                     # Static Go server (CGO_ENABLED=0, pure-Go SQLite WAL)
│   ├── cmd/server/main.go          # Entry point, env config, graceful shutdown
│   ├── deploy/                     # Caddyfile, env.example, systemd unit, setup-vm.sh
│   ├── internal/
│   │   ├── api/                    # REST router, Bearer auth, BMS parse endpoints
│   │   ├── engine/                 # Seat rules, baseline/block differ, scheduler, throttle
│   │   ├── model/                  # Domain types & IST time helpers
│   │   ├── provider/
│   │   │   ├── bms/                # doTrans.aspx poller, strData/discovery parsers
│   │   │   └── district/           # api.edition.in client, colAreas/v3/SSR parsers
│   │   ├── push/                   # Data-only FCM client (Firebase HTTP v1 API)
│   │   └── store/                  # SQLite WAL persistence & seat-map cache
│   └── testdata/                   # Captured BMS & District JSON fixtures
│
├── android-app/                    # Thin Kotlin + Jetpack Compose Android client
│   └── app/src/main/java/com/myseat/app/
│       ├── data/                   # BackendApiClient (OkHttp), BmsWebViewRelay, SettingsStore
│       ├── fcm/                    # SeatMessagingService, NotificationActionsReceiver, HandoffRouter
│       ├── model/                  # Kotlinx-serialization API DTOs
│       └── ui/                     # HomeScreen, AddWatchScreen, SeatMapDetailScreen, SettingsScreen
│
├── my_seat_product_requirements_document_v1_1.md
└── my_seat_technical_architecture_design_v1_1.md
```

## Self-Hosting Setup Guide

> **Secrets Notice:** All credentials and machine-specific files (`google-services.json`, `keystore.properties`, `.env`, `firebase-sa.json` / `*firebase*.json`, `*service-account*.json`, `local.properties`, `*.jks`, `*.keystore`, `*.key`) are strictly `.gitignore`d and must be supplied by you.

### 1. Prerequisites

- **Go 1.26+** (for building the backend binary)
- **JDK 17 + Android SDK** (`compileSdk 35`, `minSdk 29`) and Gradle
- **Ubuntu 24.04 Linux VM** (e.g. Oracle Cloud Always Free `VM.Standard.E2.1.Micro` with 1 GB swap enabled and ports `80`/`443` open in your cloud security list)
- **Firebase Project** (Spark / free plan) with Cloud Messaging enabled

### 2. Firebase Setup (Push Notifications)

1. Create a Firebase project and register an Android app with package name `com.myseat.app`.
2. Download `google-services.json` and place it at `android-app/app/google-services.json` (debug builds also compile without it, but FCM requires it).
3. In Firebase Project Settings → **Service accounts**, generate a private key JSON file (e.g. `firebase-sa.json`) and copy it to `/opt/myseat/firebase-service-account.json` on your server.

### 3. Build & Deploy the Go Backend

Cross-compile a static Linux `amd64` binary from `backend-go/`:

```bash
cd backend-go
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/myseat-server ./cmd/server
```

On your Ubuntu 24.04 VM:

1. Copy `bin/myseat-server` to `/opt/myseat/myseat-server` (`chmod +x /opt/myseat/myseat-server`).
2. Copy `backend-go/deploy/` to the VM and run `sudo bash setup-vm.sh` (installs Caddy, opens ports `80`/`443` in `iptables`, installs `myseat.service` and `/etc/caddy/Caddyfile`, and seeds `/opt/myseat/.env`).
3. Point a domain (e.g. a free DuckDNS subdomain like `myseat.duckdns.org`, an IP-based wildcard DNS domain, or a custom domain) to your VM's public IP so Caddy can provision automatic Let's Encrypt TLS certificates.
4. Edit `/opt/myseat/.env` on the VM:

```ini
MYSEAT_ADDR=127.0.0.1:8080
MYSEAT_DB_PATH=/opt/myseat/data/myseat.db
MYSEAT_BEARER_TOKEN=<generate-strong-random-token>
MYSEAT_FCM_CREDENTIALS=/opt/myseat/firebase-service-account.json
MYSEAT_DOMAIN=<your-domain-pointing-to-vm>
```

5. Configure Caddy's domain environment drop-in if needed (`/etc/systemd/system/caddy.service.d/myseat.conf` with `Environment=MYSEAT_DOMAIN=<your-domain>`), then restart both services:

```bash
sudo systemctl daemon-reload
sudo systemctl restart myseat caddy
curl https://<your-domain>/health
```

### 4. Build the Android APK

1. Ensure `android-app/local.properties` points to your Android SDK (`sdk.dir=...`).
2. For a signed release APK, create `android-app/keystore.properties` (kept `.gitignore`d):

```properties
storeFile=path/to/your-release.jks
storePassword=your-store-password
keyAlias=your-key-alias
keyPassword=your-key-password
```

3. Build and test from `android-app/`:

```bash
gradle :app:testDebugUnitTest
gradle :app:assembleRelease
```

4. Install the APK on your device, open **Settings**, and enter your **Backend Base URL** (`https://<your-domain>`) and **Bearer Token** (`MYSEAT_BEARER_TOKEN`).

## Running Tests

```bash
# Backend unit & fixture tests
cd backend-go && go test -count=1 ./...

# Android unit tests
cd android-app && gradle :app:testDebugUnitTest --console=plain
```
