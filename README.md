# xtesla

English | [简体中文](README.zh-CN.md)

A read-only mobile dashboard for TeslaMate. Data is read directly from the PostgreSQL database used by TeslaMate, never through Grafana, and xtesla does not modify TeslaMate itself. The app has no login page and only accepts requests from localhost or Tailscale hosts.

## Screenshots

All screenshots use synthetic demo data. Vehicle names, VIN suffix, trips, addresses, and statistics are fictional. Basemap tiles are provided by OpenStreetMap for visual context only.

| Vehicle | Drives |
| :---: | :---: |
| ![Vehicle overview](docs/screenshots/overview.png) | ![Drive history](docs/screenshots/drives.png) |
| **Driving statistics** | **City footprints** |
| ![Driving statistics](docs/screenshots/stats.png) | ![City footprints](docs/screenshots/footprints.png) |

## Architecture

A from-scratch deployment uses two Compose stacks that share the same PostgreSQL instance and Docker network:

```text
Tesla vehicle
    │
    ▼
TeslaMate ──────► PostgreSQL ◄────── xtesla
    │                 ▲
    ├──► Grafana      │
    └──► Mosquitto    │
                      │
           read-only role teslamate_ro
```

Default ports:

| Service | Default address | Purpose |
| --- | --- | --- |
| TeslaMate | `http://localhost:4000` | Token setup and TeslaMate web interface |
| Grafana | `http://localhost:3000` | TeslaMate dashboards |
| xtesla | `http://localhost:8088` | Read-only mobile dashboard |
| PostgreSQL | Not published | Available only on the container network |

TeslaMate and Grafana bind to `127.0.0.1` by default. xtesla rejects LAN IP and public-domain `Host` headers, allowing only localhost, `*.ts.net`, and Tailscale IP addresses.

## Tech stack

- Backend: Go 1.25+, `net/http`, `pgx`
- Frontend: Vue 3, Vite, TypeScript, ECharts, Leaflet
- Deployment: Docker Compose; xtesla can be built entirely in Docker or prebuilt on the host
- Default port: `8088`

## Features

- Access control: only localhost, Tailscale MagicDNS (`*.ts.net`), and Tailscale IP addresses
- Vehicle status: battery, range, odometer, temperatures, tire pressure, location, climate/battery-heater/defroster/fan flags, sentry on/off state, and a 7-day remaining-range chart sourced from vehicle position samples
- Parked / driving / charging and online / asleep / offline state
- Drives, charging, and sentry pages default to the last 7 days and share Today, 7-day, 30-day, and custom-range filters with the same four-metric summary cards
- Drives load 20 rows per page with a load-more action; the summary shows drive count, distance, duration, and active days for the selected range
- Adjacent drives are merged in the list UI when the gap is at most 3 minutes, or at most 10 minutes when either segment is shorter than 0.5 km or 3 minutes; original drive entries remain available
- A persistent map on the Drives page draws all tracks in the selected range
- Recent drives open directly in the detail view with start and destination addresses
- Drive detail: route map, distance driven, actual range loss, energy consumed, average consumption, and speed/battery curves
- Charging log with charge count, separate fast/slow energy totals, duration, and active-day summaries; rows show energy added, duration, and battery levels, while each detail view includes power and battery curves, location, average power, grid energy, and cost
- Charging map: aggregates every geolocated charging location in the selected range, labels markers with visit counts, supports fullscreen, and returns at most 200 locations
- The bottom navigation has four primary sections: Vehicle, Drives, Charging, and Statistics; sentry opens from Vehicle and footprints open from Statistics
- City footprint map: a single-screen mobile view opened from Statistics, with a green mask over visited city boundaries, visit counts, and visit days
- Sentry log (opened from the Vehicle page): reads the local SQLite `sentry_logs` from the WeChat TeslaMate bot and shows trigger counts, active days, locations, the latest trigger, a trend for the selected range, and trigger sessions; the mount is read-only and no addresses are uploaded
- Current position is shown as an arrow marker that rotates with the heading
- The refresh button in the title bar clears browser page caches (except city-boundary caches) and reloads the page
- Driving calendar: yearly, monthly, and daily summaries on one screen, with range gained or lost while driving, charging, and parking; the overview, monthly cards, and daily details show energy used (kWh) and average consumption, and selecting a date shows that day's drives below
- Days with charging sessions link directly to that day's charging details
- Mobile-first layout with add-to-home-screen support

## Project layout

```text
.
├── backend/                            Go API
├── frontend/                           Vue mobile frontend
├── db/readonly.sql                     Read-only database role bootstrap
├── docs/screenshots/                   Product screenshots with synthetic demo data
├── scripts/check-sensitive.sh          Pre-commit sensitive-data scan
├── .githooks/pre-commit                Tracked Git commit check
├── AGENTS.md                           Project and sensitive-data rules
├── Dockerfile                          Full multi-stage build
├── Dockerfile.runtime                  Runtime image for host-built artifacts
├── Dockerfile.runtime.dockerignore     Build context for the runtime image
├── docker-compose.teslamate.yml        TeslaMate + PostgreSQL + Grafana + MQTT
├── docker-compose.build.yml            In-Docker build overlay for xtesla
├── docker-compose.yml                  Run xtesla from host-built artifacts
├── import/                             TeslaMate manual imports; ignored by Git
├── README.md                           English documentation
├── README.zh-CN.md                     Simplified Chinese documentation
├── .env.example                        Shared environment template for both stacks
└── Makefile
```

The three Compose files serve different purposes:

- `docker-compose.teslamate.yml` creates TeslaMate, PostgreSQL, Grafana, Mosquitto, and the `teslamate_default` network.
- `docker-compose.yml` is the base file. It owns the single Compose project name and the shared service definition, and runs the host-built `frontend/dist` and `build/xtesla` artifacts.
- `docker-compose.build.yml` is an overlay merged with the base file. It only overrides the image build so both the frontend and Go backend are built inside Docker. This is recommended for a first deployment.

The in-Docker build must always be started with both files; do not run `-f docker-compose.build.yml` on its own.

## Quick start: deploy TeslaMate and xtesla from scratch

These steps target a fresh 64-bit Linux host. If TeslaMate is already running, skip to [Using an existing TeslaMate installation](#using-an-existing-teslamate-installation).

### 1. Prerequisites

- Docker Engine and Docker Compose v2
- At least 2 GB of RAM and 10 GB of free disk space
- Access to Docker Hub and outbound access to `tesla.com`
- `git` and `openssl`
- Optional: Node.js 18+ and Go 1.25+, only required for the host-prebuild workflow
- For phone access: install [Tailscale](https://tailscale.com/download) and join the phone and host to the same tailnet. MagicDNS must be enabled to use a `*.ts.net` hostname.

Check the installed versions:

```bash
docker version
docker compose version
openssl version
```

### 2. Clone the project and create configuration

```bash
git clone https://github.com/PureLo/xtesla.git
cd xtesla
mkdir -p import
cp .env.example .env
chmod 600 .env
```

Generate distinct random passwords and an encryption key:

```bash
openssl rand -hex 32   # TeslaMate ENCRYPTION_KEY
openssl rand -hex 24   # PostgreSQL administrator password
openssl rand -hex 24   # read-only database password
openssl rand -hex 24   # Grafana administrator password
```

Edit `.env` and replace at least every placeholder below:

```dotenv
TESLAMATE_BIND_ADDR=127.0.0.1
TESLAMATE_PORT=4000
GRAFANA_PORT=3000
TESLAMATE_TZ=Asia/Shanghai
TESLAMATE_DB_USER=teslamate
TESLAMATE_DB_NAME=teslamate
TESLAMATE_DB_PASS=<PostgreSQL administrator password>
TESLAMATE_ENCRYPTION_KEY=<output of openssl rand -hex 32>
TESLAMATE_GRAFANA_PASSWORD=<Grafana administrator password>

WEB_PORT=8088
APP_TIMEZONE=Asia/Shanghai
DATABASE_HOST=database
DATABASE_PORT=5432
DATABASE_NAME=teslamate
DATABASE_USER=teslamate_ro
DATABASE_PASS=<read-only database password>
```

Notes:

- `TESLAMATE_DB_PASS` is the administrator password used by TeslaMate.
- `DATABASE_PASS` is the read-only password used by xtesla. Use a different value.
- `TESLAMATE_ENCRYPTION_KEY` encrypts Tesla API tokens. Do not change it after the first start, or existing tokens cannot be decrypted.
- `TESLAMATE_TZ` controls the TeslaMate container timezone. `APP_TIMEZONE` controls xtesla's calendar boundaries. Set both to `Asia/Shanghai` unless you intentionally need another timezone.
- `.env` is ignored by `.gitignore`. Never commit it.
- Hex or alphanumeric passwords are recommended. If you use single quotes, `$`, or other shell metacharacters, review the shell and Compose escaping rules first.

### 3. Start TeslaMate

```bash
docker compose -f docker-compose.teslamate.yml up -d
docker compose -f docker-compose.teslamate.yml ps
docker compose -f docker-compose.teslamate.yml logs -f --tail=100 teslamate
```

This Compose file uses `postgres:18-trixie` to match the current deployment structure and mounts the project-local `./import` directory. Wait until `teslamate-database-1` is healthy and TeslaMate has completed its database migrations, then open:

```text
http://localhost:4000
http://localhost:3000
```

On a remote server, create SSH tunnels from your local machine:

```bash
ssh -L 4000:127.0.0.1:4000 -L 3000:127.0.0.1:3000 user@your-server
```

TeslaMate does not generate the initial Tesla tokens for you. Use one of the recommended tools:

- [Tesla Auth (macOS/Linux/Windows)](https://github.com/adriankumpf/tesla_auth/releases/latest)
- [Auth app for Tesla (iOS/macOS)](https://apps.apple.com/us/app/auth-app-for-tesla/id1552058613)
- [TeslaMate token documentation](https://docs.teslamate.org/docs/installation/tokens)

Open `http://localhost:4000` and enter the access token and refresh token on the sign-in page. Then:

1. Open `http://localhost:3000` and sign in as `admin` with `TESLAMATE_GRAFANA_PASSWORD` from `.env`.
2. In TeslaMate, open **Settings → URLs** and configure the Web App and Dashboards URLs.
3. For local-only access, use `http://localhost:4000` and `http://localhost:3000`.

### 4. Create the xtesla read-only database role

Run this after TeslaMate has initialized its database tables:

```bash
docker compose -f docker-compose.teslamate.yml exec -T database \
  psql -U teslamate -d teslamate \
  -v ro_password='<same read-only password as DATABASE_PASS>' \
  < db/readonly.sql
```

The script creates `teslamate_ro` and grants `SELECT` on the following tables without granting write access:

- `cars`
- `car_settings`
- `positions`
- `drives`
- `states`
- `charging_processes`
- `charges`
- `addresses`
- `geofences`

If you changed `TESLAMATE_DB_USER` or `TESLAMATE_DB_NAME`, update the `psql -U` and `-d` arguments above, as well as the fixed database name in `db/readonly.sql`.

If the script reports missing tables, TeslaMate has not finished initializing. Wait until its web interface is available and run the script again.

### 5. Start xtesla

Choose one of the following deployment modes.

#### Option A: build everything in Docker (recommended for first deployment)

The host does not need Go or Node.js:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
docker compose -f docker-compose.yml -f docker-compose.build.yml logs -f --tail=100
```

The first build pulls `golang:alpine`, installs Node.js, and may take several minutes. If Docker Hub, npm, or Go dependency downloads time out, uncomment the relevant values in `.env`:

```dotenv
GO_IMAGE=docker.1ms.run/library/golang:alpine
NPM_REGISTRY=https://registry.npmmirror.com
GOPROXY=https://goproxy.cn,direct
```

Rebuild after changing them. These three settings only affect the Docker build and are not present in the final xtesla runtime image.

#### Option B: prebuild on the host (recommended for repeated development)

Requires Node.js 18+ and Go 1.25+:

```bash
make up
```

`make up` builds the frontend and Go binary on the host, then packages them into the Alpine runtime image defined by `Dockerfile.runtime`.

### 6. Open xtesla

Allowed addresses:

```text
http://localhost:8088
http://127.0.0.1:8088
http://<tailscale-ip>:8088
https://<hostname>.<tailnet>.ts.net
```

Direct access through the host's LAN IP returns `403 Forbidden`. Tailscale Serve terminates HTTPS and proxies requests to the local HTTP port:

```bash
tailscale serve --bg http://localhost:8088
```

After the phone joins the same tailnet, open:

```text
https://<hostname>.<tailnet>.ts.net
```

The exact Tailscale syntax depends on the installed version. If the page does not load, check:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
curl http://localhost:8088/api/health
```

### 7. Optional: configure AMap

Add the following values to `.env`:

```dotenv
VITE_AMAP_KEY=<Web JS API key>
VITE_AMAP_SECURITY_CODE=<Web JS API security code>
AMAP_WEB_SERVICE_KEY=<Web Service API key>
```

The frontend must be rebuilt after changing an AMap key:

```bash
# In-Docker build deployment
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# Host-prebuild deployment
make up
```

See [Configuring AMap](#configuring-amap) for the full setup.

## Using an existing TeslaMate installation

If TeslaMate is already running:

1. Do not start `docker-compose.teslamate.yml`, which would cause port and database conflicts.
2. Confirm that the Docker network is named `teslamate_default`:

   ```bash
   docker network ls | grep teslamate_default
   ```

3. Configure the existing database connection and a new read-only password in `.env`.
4. Run the read-only role setup against the existing database container:

   ```bash
   docker exec -i teslamate-database-1 \
     psql -U teslamate -d teslamate \
     -v ro_password='<same read-only password as DATABASE_PASS>' \
     < db/readonly.sql
   ```

5. (Optional) To enable the sentry page, point `.env` at the WeChat TeslaMate `config` directory:

   ```dotenv
   WEMATE_DATA_DIR=/path/to/wechat-teslamate/config
   ```

   The directory is mounted read-only at `/wemate`. xtesla only reads `sentry_logs` from `data.db` and never modifies or uploads it.

6. Start xtesla with `make up`, `make up-build`, or `docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build`.

If the existing TeslaMate Compose project has a different name, its network name will differ too. Update the `external: true` network name at the end of `docker-compose.yml`; the build overlay inherits it.

## Operations

Check status and logs:

```bash
docker compose -f docker-compose.teslamate.yml ps
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
docker compose -f docker-compose.teslamate.yml logs -f --tail=100
docker compose -f docker-compose.yml -f docker-compose.build.yml logs -f --tail=100
```

Read the official upgrade notes before updating TeslaMate:

```bash
docker compose -f docker-compose.teslamate.yml pull
docker compose -f docker-compose.teslamate.yml up -d
```

Update xtesla:

```bash
git pull

# In-Docker build deployment
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# Host-prebuild deployment
make up
```

If you are upgrading from a release that used the old `mobile-web` service name, remove the orphaned container once before starting:

```bash
docker compose -f docker-compose.yml down --remove-orphans
```

Stop the services:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml down
docker compose -f docker-compose.teslamate.yml down
```

`down` does not remove database volumes. Do not run `docker compose down -v` casually: it removes persistent PostgreSQL, Grafana, and TeslaMate data.

## Troubleshooting

- `403 Forbidden`: do not use the host's LAN IP. Use `localhost`, a Tailscale IP, or a `*.ts.net` hostname.
- `DATABASE_PASS is required`: `.env` is missing or `DATABASE_PASS` is empty. xtesla receives only explicitly selected environment variables and does not inherit the TeslaMate administrator password.
- xtesla fails its health check: confirm that the `teslamate_default` network exists, the database container is healthy, and `db/readonly.sql` has been executed.
- Port conflict: change `TESLAMATE_PORT`, `GRAFANA_PORT`, or `WEB_PORT` in `.env`, then restart the affected stack.
- Docker dependency download timeout: enable the `GO_IMAGE`, `NPM_REGISTRY`, and `GOPROXY` mirror settings in `.env`.
- AMap is not displayed: confirm that the key is a **Web JS API** key, the security code is present, and the hostname is allowed by the key's domain restrictions. Rebuild the frontend after changing the key.

## Local development

Frontend:

```bash
cd frontend
npm install
npm run dev
```

Vite listens on `5173` by default and proxies `/api` to `http://localhost:8080`.

Backend:

```bash
cd backend
DATABASE_HOST=<reachable database host> \
DATABASE_NAME=teslamate \
DATABASE_USER=teslamate_ro \
DATABASE_PASS=<read-only password> \
WEB_DIST=../frontend/dist \
go run ./cmd/server
```

During development, use `http://localhost:5173`, `http://127.0.0.1:5173`, or `http://localhost:8080`.

PostgreSQL does not publish port `5432` to the host. For local backend development, use the database container's network IP or run the backend container on the `teslamate_default` network.

## Validation

```bash
make test
make build
docker compose -f docker-compose.teslamate.yml config --quiet
docker compose -f docker-compose.yml -f docker-compose.build.yml config --quiet
docker compose -f docker-compose.yml config --quiet
```

All Compose commands require `.env`. The TeslaMate stack requires `TESLAMATE_DB_PASS`, `TESLAMATE_ENCRYPTION_KEY`, and `TESLAMATE_GRAFANA_PASSWORD`; both xtesla stacks require `DATABASE_PASS`. `--quiet` validates the configuration without printing the rendered secrets.

## Configuring AMap

1. Sign in to the [AMap Open Platform console](https://console.amap.com/dev/key/app).
2. Open **Application Management**, create an application, and click **Add Key**.
3. Select **Web JS API** as the platform.
4. Copy the generated `Key` and security code (`securityJsCode`).
5. Add them to `.env` in the project root:

```dotenv
VITE_AMAP_KEY=your-web-js-api-key
VITE_AMAP_SECURITY_CODE=your-security-code
```

6. Rebuild and restart:

```bash
# In-Docker build deployment
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# Host-prebuild deployment
make up
```

The AMap key is compiled into the frontend by Vite; it is not a container runtime variable. You must rebuild after changing it. After refreshing the page, the map should show the AMap attribution.

If the key has domain restrictions, add `localhost` and your Tailscale hostname. For local-only testing, you can temporarily remove the restrictions. `INVALID_USER_DOMAIN` usually indicates a domain restriction mismatch. The security code is embedded in the static frontend bundle, so do not use the current plaintext injection approach for a public internet deployment.

Docker may warn that `VITE_AMAP_KEY` is used in `ARG` / `ENV`. This is expected because Vite injects map settings at build time. The AMap security code remains in the static frontend output; never commit `.env` or build artifacts to a public repository.

### Configuring reverse geocoding

The **Web JS API** key cannot call reverse-geocoding services. Create a separate **Web Service** key in the AMap console:

1. Open **Application Management** and click **Add Key** in the same application.
2. Select **Web Service** as the platform.
3. Add the key to `.env`:

```dotenv
AMAP_WEB_SERVICE_KEY=your-web-service-key
```

4. Restart xtesla:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d

# Or for the host-prebuild deployment
make up
```

The backend proxies requests through `/api/geocode/reverse`, so this key is not included in the frontend bundle. Both the backend and frontend cache addresses by coordinates in memory for 24 hours; caches reset when the service or browser page restarts. If the key is missing, the quota is exhausted, or the request fails, the UI shows raw coordinates.

## API

```text
GET  /api/health
GET  /api/vehicles
GET  /api/vehicles/{id}/status
GET  /api/vehicles/{id}/activity?hours=24
GET  /api/vehicles/{id}/battery-range?start=2026-12-04&end=2026-12-10&limit=240
GET  /api/vehicles/{id}/drives?limit=20&offset=0
GET  /api/vehicles/{id}/stats?months=6
GET  /api/vehicles/{id}/calendar?year=2026&month=12
GET  /api/vehicles/{id}/tracks?start=2026-12-01&end=2026-12-03
GET  /api/vehicles/{id}/footprints
GET  /api/vehicles/{id}/sentry?days=7&limit=30&offset=0
GET  /api/vehicles/{id}/sentry?start=2026-12-05&end=2026-12-06&limit=30&offset=0
GET  /api/vehicles/{id}/charges?limit=20&offset=0&start=2026-12-01&end=2026-12-31
GET  /api/vehicles/{id}/charges/map?start=2026-12-01&end=2026-12-31
GET  /api/drives/{id}
GET  /api/charges/{id}
GET  /api/geocode/reverse?lat=<latitude>&lng=<longitude>
GET  /api/geocode/district?name=成都市
```

None of the endpoints require login.

## Data behavior

- TeslaMate stores timestamps in UTC. The API returns RFC3339 UTC timestamps, and the browser displays them in the phone's local timezone.
- TeslaMate does not continuously report data while the vehicle is asleep. The UI shows the last update time and marks the data as stale when appropriate.
- The current database schema does not contain door, window, lock, charge-cable connection, or service-mode state. Those fields require a future Tesla Fleet API or Telemetry integration.
- Current parked/driving/charging state comes from open `drives` and `charging_processes` rows. Connectivity comes from `states`; climate and sentry state are overlaid from TeslaMate's retained MQTT topics, while battery-heater, defroster, and fan flags come from the latest `positions` row. Stale climate/fan flags are not shown while the car is offline, and fan is only shown when climate is on. The UI labels a non-charging car as "not charging", not "unplugged", because cable connection is not available.
- The vehicle-page rolling 24-hour activity bar merges `drives` and `charging_processes` intervals in chronological order. Overlaps are counted once, and time not covered by a drive or charging session is classified as parked. The API accepts `hours=1..72` and defaults to 24 hours.
- TeslaMate addresses come from its reverse-geocoding results and are stored in the `addresses` table.
- xtesla never modifies or deletes TeslaMate's drives. It only collapses adjacent drives in the drive list and daily drive view; calendar and aggregate statistics still use the original `drives` rows.
- Drive merge rule: adjacent drives are collapsed when the gap is at most 3 minutes, or at most 10 minutes when either segment is shorter than 0.5 km or 3 minutes. A merged card opens the combined trip, and each original drive remains accessible from the card and the merged detail.
- If a drive has no start or destination address, the frontend asks the backend for AMap reverse geocoding. The list shows a compact AOI name (or a shortened address) while the full address remains available as the tooltip; without `AMAP_WEB_SERVICE_KEY`, or when the lookup fails, raw coordinates are shown.
- The vehicle-page range chart comes from TeslaMate's `positions` table and is independent of charging sessions. It plots actual remaining range, using rated range first and falling back to ideal range, and downsamples the selected period to at most 600 points. The default vehicle-page window is the last 7 days; the hover tooltip shows the actual remaining range in km.
- Charging sessions come from TeslaMate's `charging_processes` and `charges` tables. Session totals come from `charging_processes`. A detail response returns at most about 360 simplified `charges` samples.
- Charging locations use the address linked to `charging_processes.address_id`; when it is missing, the start position coordinates are used and can be enriched with the same reverse-geocoding flow as drives.
- The charging map groups locations by address and an approximately 110 m coordinate grid, orders them by charge count, ignores sessions without coordinates, and returns at most 200 places.
- With `VITE_AMAP_KEY` and `VITE_AMAP_SECURITY_CODE`, the app uses the AMap Web JS API and converts map coordinates from WGS84 to GCJ-02. If AMap is not configured or fails to load, the map falls back to OpenStreetMap.
- The OSM tile URL can be replaced with `VITE_MAP_TILE_URL`.
- A single drive returns at most about 400 simplified track points to avoid loading tens of thousands of positions on a phone.
- Drive energy metrics are computed per drive: range loss is the start-to-end ideal-range difference (rated range fallback, clamped at zero); energy consumed integrates `positions.power` over time, capping each sampling interval at 120 seconds; average consumption is energy consumed divided by distance, in kWh/100 km.
- Statistics energy consumption uses the same range-loss baseline: battery energy per km comes from valid charging sessions (`charge_energy_added / range gain`), falling back to `cars.efficiency`; average consumption is total energy used divided by distance, in kWh/100 km.
- The drives and charging pages both use a List / Map switch below the summary cards and default to List mode. The drives page loads filtered tracks only in Map mode, and changing the filter discards the previous track summary.
- The range-track endpoint uses at most the latest 80 drives and about 64 simplified points per drive. If the limit is exceeded, the response includes a `truncated` flag.
- City-footprint results are cached in the backend for 5 minutes. A request with `refresh=1` recalculates them.
- City footprints are also cached in browser storage for 24 hours. Cached data is shown first and refreshed in the background. The title-bar refresh clears the local footprint cache.
- AMap city boundaries are cached in the backend and browser for 7 days. Boundary points are simplified before transmission to reduce mobile transfer and rendering time.
- Concurrent requests for the same city boundary are coalesced in the backend to avoid duplicate AMap quota usage.
- The title-bar refresh clears `localStorage` (except `xtesla:cache:district:*`), `sessionStorage`, Cache Storage, and registered Service Workers, then reloads the page.
- Visited provinces and cities are derived from drive start and destination endpoints. TeslaMate's resolved address hierarchy is used when present; otherwise the backend resolves the endpoint coordinates through AMap. A city's map position is the average of its endpoint coordinates.
- Visits are collapsed by calendar day: multiple drives through the same city on one day count as one visit day.
- Sentry records come from the WeChat TeslaMate bot's local SQLite `sentry_logs`, not TeslaMate PostgreSQL. The backend copies the database to `/tmp` and queries it read-only, merging triggers with the same address and gaps of at most 30 minutes into sessions. It does not call external map or geocoding services and does not log addresses.

## Security model

- Sensitive-data rules are defined in `AGENTS.md` and apply to every conversation and commit. Run `./scripts/check-sensitive.sh` before committing; enable the tracked hook once with `git config core.hooksPath .githooks`.
- xtesla has no built-in authentication. Anyone who can reach the port with an allowed `Host` header can read vehicle data.
- xtesla rejects requests whose `Host` is not localhost, `*.ts.net`, or a Tailscale IP. This filter is not a replacement for a firewall or Tailscale ACLs.
- TeslaMate and Grafana bind only to `127.0.0.1` by default and do not have xtesla's Host filter. Never expose ports `4000`, `3000`, or `8088` directly to the public internet.
- Use Tailscale, a VPN, or a controlled reverse proxy for remote access, together with firewall rules and Tailscale ACLs.
- PostgreSQL is available only on the internal Docker network; port `5432` is not published to the host.
- The xtesla container receives only the read-only database user, database name, and an optional AMap Web Service key. It does not receive `TESLAMATE_DB_PASS`, the TeslaMate encryption key, or the Grafana administrator password.
- The frontend contains no database credentials. All database queries run in the Go backend.
- `.env` contains database passwords, the TeslaMate encryption key, and the Grafana password. It is ignored by `.gitignore`; never commit it.
- The host-prebuild runtime image is based on `docker.1ms.run/library/alpine:latest`. It contains only the static binary, frontend assets, CA certificates, and timezone data; it does not contain the Go toolchain or Node.js.
- The in-Docker build uses `scratch` for the final stage, further reducing image size and attack surface.
- A true offline PWA requires HTTPS. Without trusted HTTPS, the app still provides a responsive web UI and a home-screen shortcut.
