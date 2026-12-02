# Codebase Context — NBA_Go
Updated: 2026-12-01

## Overview
`NBA_Go` is a high-performance NBA statistics REST API, Basketball Reference ETL ingestion engine, and observability stack built in Go (Fiber v2) and PostgreSQL. It scrapes game schedules, box scores, line scores, player season/playoff totals, advanced metrics (PER, WS, VORP, BPM), and player shot chart coordinates, persists them with GORM using read/write splitting via HAProxy, and serves paginated/filtered queries behind NGINX with multi-tier Cloudflare edge caching headers, dual-stack IPv4/IPv6 networking, rate limiting, and Prometheus/Grafana monitoring (including HAProxy, NGINX syslog cache, and Cloudflare GraphQL edge exporters). *(Graph note: no `.codegraph/` directory exists; `codebase-memory-mcp` index is stale from `2026-09-03`, so all details below were verified directly against repository files.)*

## Stack
- **Language & Runtime**: Go (`go 1.23.0`, `toolchain go1.24.2` in `go.mod:3,5`; API container builder `golang:1.24-bullseye` → `debian:bookworm-slim` in `Dockerfile:2,21`; `cfexporter` builder `golang:1.24-alpine` → `gcr.io/distroless/static-debian12:nonroot` in `cmd/cfexporter/Dockerfile:3,11`).
- **Web Framework**: Go Fiber v2 (`github.com/gofiber/fiber/v2 v2.52.6` in `go.mod:9`).
- **Persistence & ORM**: GORM `v1.25.12` (`gorm.io/gorm`), PostgreSQL driver `v1.6.0` (`gorm.io/driver/postgres`), SQLite driver `v1.5.7` (`gorm.io/driver/sqlite`, used in in-memory unit tests), DBResolver `v1.5.3` (`gorm.io/plugin/dbresolver`) (`go.mod:16-19`).
- **HTML Scraping & Parsing**: `github.com/PuerkitoBio/goquery v1.10.3`, `golang.org/x/net v0.40.0` (`go.mod:8,15`).
- **Reverse Proxy & Caching**: NGINX (`nginx:stable` in `nginx/Dockerfile:1`) with `proxy_cache api_cache` (`10m` keys zone, `100m` max size, `30s` 200-response TTL in `nginx/nginx.conf:8,45-46`) and referer blacklisting (`nginx/nginx.conf:15-19,34-36`).
- **Metrics & Observability**:
  - Prometheus Go Client `v1.22.0` (`github.com/prometheus/client_golang` in `go.mod:11`).
  - Prometheus (`prom/prometheus:latest` in `prometheus/Dockerfile:1`) and Grafana (`grafana/grafana:latest` in `grafana/Dockerfile:1`).
  - HAProxy Exporter (`prom/haproxy-exporter:v0.15.0` in `docker-compose.yml:52`).
  - NGINX Syslog Log Exporter (`quay.io/martinhelmich/prometheus-nginxlog-exporter:v1.11.0` in `nginx/Dockerfile.log-exporter:4`).
  - Cloudflare Edge Analytics Exporter (`cmd/cfexporter/main.go`).
- **API Docs**: Swagger / OpenAPI 2.0 via `github.com/swaggo/swag v1.16.4` and `github.com/swaggo/fiber-swagger v1.3.0` (`go.mod:13-14`).
- **Testing**: Go standard `testing` + `github.com/stretchr/testify v1.10.0` (`go.mod:12`).
- **Package Management**: Go Modules (`go.mod`, `go.sum`).

## Layout
- `main.go`: Application entrypoint; switches between CLI `import-data` ETL mode (`main.go:53-83`) and HTTP API server listening dual-stack on `[::]:5000` (`main.go:139-150`).
- `import.go`: Scraper orchestration workflows for advanced stats, totals, schedules, box scores, shot charts, and playoff game tagging. *(Has uncommitted local edits advancing schedule months to include `december` and box score start date to `2026-11-20`.)*
- `cmd/`: Standalone binaries:
  - `cmd/generate_key.go`: Generates 32-byte cryptographic random API keys.
  - `cmd/cfexporter/`: Polls Cloudflare GraphQL Analytics API and serves edge cache counters on `:9200/metrics`.
- `config/`: Database initialization (`config/database.go`) managing DSNs, connection pooling, HAProxy R/W splitting, pool metrics collection, and GORM `AutoMigrate`.
- `controllers/`: HTTP handlers, query parsing, DTO mapping, health probes, and key admin routes (`game_controller.go`, `player_total_controller.go`, `player_advanced_controller.go`, `player_shot_chart_controller.go`, `health_controller.go`, `api_key_controller.go`).
- `models/`: GORM schema definitions (`api_key.go`, `game.go`, `player_total_stat.go`, `player_advanced_stat.go`, `player_shot_chart.go`).
- `routes/`: Fiber route groups and per-route `EdgeCache` middleware strategies (`game_routes.go`, `player_total_routes.go`, `player_advanced_routes.go`, `player_shot_chart_routes.go`).
- `services/`: Basketball Reference HTML scrapers and batch GORM upserts (`player_total_scrape_service.go`, `player_advanced_playoffs_scrape_service.go`, `player_shot_chart_scrape_service.go`, `game_scrape_service.go`, `box_score_scrape_service.go`, `line_score_scrape_service.go`, `helpers.go`).
- `utils/`: Shared HTTP client (`http_client.go`), jittered sleep (`sleep.go`), team mappings (`teams.go`), Prometheus metrics & DB pool collector (`metrics/metrics.go`), API key hashing (`security/api_key.go`), and Fiber middlewares (`middleware/{api_key_middleware,edge_cache,edge_cache_test,logger_middleware,metrics_middleware,rate_limiter}.go`).
- `nginx/`: Reverse proxy config (`nginx.conf`), container builds (`Dockerfile`, `Dockerfile.log-exporter`), and syslog exporter mapping (`nginxlog-exporter.yml`).
- `prometheus/` & `grafana/`: Prometheus scrape targets (`prometheus/prometheus.yml`), pre-provisioned Grafana datasources/dashboards (`grafana/provisioning/`, `grafana/dashboards/production_health_overview.json`, `nba_api_overview.json`).
- `docs/` & `swagger/`: Generated Swagger 2.0 specs (`docs/docs.go`, `swagger.json`, `swagger.yaml`), architecture/load-testing docs, and v1 query redesign spec (`docs/superpowers/specs/2026-11-04-api-v1-query-redesign-design.md`).
- `test/`: Go load generator (`loadtest.go`), unit tests (`loadtest_test.go`), automated suite runner (`run_suite.sh`), and gitignored benchmark outputs (`results/`, `results.log`, `bin/`).
- `.github/`: Scheduled import-window automation workflow (`workflows/advance-import.yml` on branch `remote`), generator script (`scripts/generate-import.sh`), and state file (`import-state.json`).

## Architecture
- **Ingress & Reverse Proxy**: NGINX (`nginx/nginx.conf:27-74`) listens on container `:8080`/`:80` (host `:8081` in `docker-compose.yml:46`), round-robins across `api1:5000`, `api2:5000`, `api3:5000` (`nginx/nginx.conf:21-25`), caches `/api/` HTTP 200 responses for 30s (`nginx/nginx.conf:45-50`), blocks listed referers with 403 (`nginx/nginx.conf:15-19,34-36`), emits `X-Cache-Status`, and streams `/api/` access logs over UDP syslog to `nginx-log-exporter:5531` (`nginx/nginx.conf:43`).
- **HTTP Transport & Middleware Chain**: Fiber binds dual-stack via `net.Listen("tcp", ":5000")` + `app.Listener(ln)` (`main.go:140-149`) with 15s read/write timeouts (`main.go:89-99`). Middleware order: CORS (`main.go:102`) → Brotli/Gzip `LevelBestSpeed` compression (`main.go:105-107`) → `StructuredLogger` injecting `X-Request-ID` (`main.go:110`, `utils/middleware/logger_middleware.go:12-35`) → `RateLimiter` (`main.go:111`, `utils/middleware/rate_limiter.go:14-63`) → `MetricsMiddleware` (`main.go:112`, `utils/middleware/metrics_middleware.go:12-33`).
- **Edge Cache Tiers**: `utils/middleware/edge_cache.go:14-71` sets `Cache-Control`, `Cache-Tag`, and `Vary: Accept-Encoding, Origin` for GET/HEAD requests (and forces `no-store` for non-idempotent methods):
  - `Immutable` (`s-maxage=2592000`): `/api/playershotchart/` (`routes/player_shot_chart_routes.go:16`).
  - `SemiDynamic` (`max-age=60, s-maxage=86400, stale-while-revalidate=600`): `/api/games/` (`routes/game_routes.go:15`), `/api/playertotals/` (`routes/player_total_routes.go:16`), `/api/playeradvancedstats/` (`routes/player_advanced_routes.go:16`).
  - `NoCache`: `/api/*/scrape` trigger routes (`routes/player_*_routes.go:14`).
- **Database R/W Splitting & Pool Telemetry**: `config/database.go:69-138` configures GORM `dbresolver` routing writes to `DB_WRITE_HOST:DB_WRITE_PORT` (default `178.105.149.129:5437`) and reads to `DB_READ_HOST:DB_READ_PORT` (default `178.105.149.129:5438`) with `MaxIdleConns=10`, `MaxOpenConns=50`, `ConnMaxIdleTime=30m`, `ConnMaxLifetime=2h`. A background goroutine polls `sql.DBStats` for both pools every 5s (`utils/metrics/metrics.go:89-143`).
- **Health Probes**: `controllers/health_controller.go:28-124` exposes `/health/live` (`/healthz`) and `/health/ready` (`/readyz`), the latter pinging both `dbresolver.Write` and `dbresolver.Read` with a 2s timeout and returning `503 DEGRADED` if either fails.
- **Observability Pipeline**: Prometheus scrapes `prometheus` (`localhost:9090`), `nba-api` (`api1..3:5000/metrics`), `haproxy` (`haproxy-exporter:9101`), `cf-edge` (`cf-exporter:9200`), and `nginx-cache` (`nginx-log-exporter:4040`) every 15s (`prometheus/prometheus.yml:1-29`).

## Entrypoints & flows
- **CLI ETL Mode (`go run . import-data` / `/nba_go import-data`)**:
  - Enters `main.go:53-83`, calls `config.InitDB(true)` (`config/database.go:69-138`) to `AutoMigrate` all 10 models on `dbresolver.Write`.
  - Runs active importers in `import.go` (`importPlayerAdvanced`, `importPlayerTotalsScrape`, `importGameSchedules`, `importBoxScores`; playoff totals/advanced, playoff game marking, and shot chart imports are currently commented out at `main.go:60-80`).
  - Services scrape Basketball Reference with `goquery`, pause using `utils.SleepWithJitter` (`utils/sleep.go:17-26`), and batch-upsert via `clause.OnConflict`.
- **Representative API Read Path (`GET /api/playertotals?season=2024&pageSize=20&page=1`)**:
  - Request hits Cloudflare edge → NGINX `location /api/` (`nginx/nginx.conf:38-61`). Cache HIT serves directly with `X-Cache-Status: HIT` and logs asynchronously to `nginx-log-exporter:5531` over UDP syslog.
  - On MISS, NGINX proxies to `go_backend` (`api1..3:5000`).
  - Fiber runs CORS → compress → `StructuredLogger` → `RateLimiter` (20 req/min/IP default; bypassed for `10.*`/`172.*`/`127.0.0.1`, `/metrics`, `/swagger*`, or valid `X-Benchmark-Key`) → `MetricsMiddleware` → `EdgeCache(SemiDynamic, "nba-player-totals")` (`routes/player_total_routes.go:16`).
  - `controllers.GetPlayerTotalStats` (`controllers/player_total_controller.go:139-251`) parses filters (`playerId`/`player_id`, `season`, `team`, `isPlayoff`, `page`, `pageSize` capped at 50, `sortBy` allowlist, `ascending`), runs `Count` + `Find` via GORM `dbresolver` (routed to read ingress `:5438`), maps rows to `PlayerTotalStatDTO`, and returns the `PlayerTotalsResponse` envelope.
- **Cloudflare Edge Exporter (`cmd/cfexporter/main.go`)**:
  - Polls Cloudflare GraphQL Analytics API (`cmd/cfexporter/main.go:27`) every `POLL_INTERVAL` (5m) over non-overlapping delayed windows (`maxWindow = 6h`), incrementing monotonic Prometheus counters `cf_edge_requests_total`, `cf_edge_response_bytes_total`, `cf_exporter_poll_errors_total`, and gauge `cf_exporter_last_success_timestamp_seconds` on `:9200/metrics` (`cmd/cfexporter/main.go:58-75`).

## Data & integrations
- **Databases**: Production PostgreSQL HA cluster behind HAProxy (`:5437` write / `:5438` read, configured via `DB_HOST`, `DB_WRITE_HOST`, `DB_WRITE_PORT`, `DB_READ_HOST`, `DB_READ_PORT` in `config/database.go:30-62`). Local Docker stack uses `postgres:15-alpine` (`docker-compose.local.yml:5-21`).
- **Core GORM Models** (`models/*.go`, migrated at `config/database.go:115-126`): `APIKey`, `PlayerAdvancedStat`, `PlayerTotalStat`, `PlayerShotChart`, `Game`, `LineScore`, `PlayerGameBasicStat`, `PlayerGameAdvStat`, `TeamGameBasicStat`, `TeamGameAdvStat`.
- **External Data Sources & APIs**:
  - Basketball Reference (`https://www.basketball-reference.com/`) scraped via `goquery` (`services/*.go`).
  - Cloudflare GraphQL Analytics API (`https://api.cloudflare.com/client/v4/graphql`, `cmd/cfexporter/main.go:27`) authenticated with `CF_API_TOKEN` for zone `7d69da33a55de2d30a9e68fef097d8d9` / host `nba.space-city.dev` (`docker-compose.yml:77-80`).
- **Auth & Access Control**:
  - Public data endpoints: Open access; `middleware.APIKeyAuth(db)` is commented out (`main.go:132`).
  - API Key mechanism (inactive on routes): `X-API-Key` SHA-256 hashed (`utils/security/api_key.go:20-23`) and constant-time verified against `api_keys` (`utils/middleware/api_key_middleware.go:14-35`).
  - Key Admin routes (`/admin/keys`, `/admin/keys/:id/revoke`): Guarded by `X-Admin-Secret == $ADMIN_SECRET` (`controllers/api_key_controller.go:15-64`).
  - Rate-limit bypass: `X-Benchmark-Key` constant-time matched against `$BENCHMARK_KEY` (`utils/middleware/rate_limiter.go:36-41`).

## Commands
- **Run API Server**: `go run .` or `./NBA_Go`
- **Build Binary**: `go build -o NBA_Go .`
- **Run ETL Import**: `go run . import-data`
- **Run All Tests**: `go test -v ./...`
- **Run Single Test**: `go test -v -run TestGetPlayerAdvancedStats .`
- **Generate API Key**: `go run cmd/generate_key.go`
- **Run Cloudflare Exporter**: `go run ./cmd/cfexporter`
- **Regenerate Swagger Docs**: `swag init -g main.go -o docs` (`README.md:314`)
- **Start Local Docker Stack**: `make up` (`docker-compose -f docker-compose.local.yml up --build -d`, `Makefile:5-6`)
- **Stop Docker Stack**: `make down` (`docker-compose down`, `Makefile:9-10`)
- **Build Load Test Binary**: `make loadtest-build` (`Makefile:27-28`) or Linux cross-build `make loadtest-build-linux` (`Makefile:31-32`)
- **Run Load Test Suite**: `make loadtest` or `make loadtest-quick` (overrides: `API_HOST=... SCENARIO=warm|cold|mix|variance|legacy|all`, `Makefile:15-24`, `test/run_suite.sh`)

## Conventions
- **Layering**: Strict separation of `routes/` (paths + `EdgeCache` tier) → `controllers/` (query validation, pagination, DTO projection) → `services/` (HTML scraping + batch DB upserts) → `models/` (GORM schemas).
- **Logging & Formatting**: Standard Go formatting (`gofmt`); structured JSON logging via `log/slog` configured at startup (`main.go:49-50`) alongside legacy `log.Printf` in `import.go` and `services/`.
- **Idempotent Upserts**: Models define composite unique indexes (e.g., `idx_total_player_season_team` in `models/player_total_stat.go:13,42-44`) paired with GORM `clause.OnConflict` for safe re-scraping.
- **Git Workflow**: Active development branch is `grafana`; recent commits mix conventional prefixes (`feat:`, `fix:`, `docs:`) with short informal messages (`cloudflare cache fix`, `bulk`, `ngrafana`). `.github/workflows/advance-import.yml` operates on the `remote` branch.

## Testing
- **Framework**: Go `testing` + `github.com/stretchr/testify/assert` (`go.mod:12`).
- **Verified Test Suite (`go test ./...` passes across 4 packages)**:
  - `main_test.go`: Route/controller integration tests (`TestGetPlayerAdvancedStats`, `TestHealthRoutes`) using in-memory SQLite (`file::memory:?cache=shared`) and Fiber's `app.Test()`.
  - `utils/middleware/edge_cache_test.go`: Unit tests for all `EdgeCache` strategies (`SemiDynamic`, `Immutable`, `Realtime`, `NoCache`, and `POST` no-cache).
  - `cmd/cfexporter/main_test.go`: Unit tests for Cloudflare GraphQL polling windows and Prometheus counter updates using `httptest` and `testutil`.
  - `test/loadtest_test.go`: Unit tests for load generator query builders, cache header parsing, page-mix weights, and latency percentiles.
- **Coverage Shape**: `controllers/`, `services/`, `routes/`, `models/`, `config/`, `utils/metrics/`, and `utils/security/` have no dedicated unit tests.
- **Load Testing Harness**: `test/loadtest.go` + `test/run_suite.sh` benchmark edge cache hits vs. cold origin DB misses (`-cacheBust`, `-varyParams`, `-endpointMix`, `-rotateIPs`, `-benchmarkKey`).

## Open questions
- **Local Compose vs. NGINX Syslog Mismatch**: `nginx/nginx.conf:43` resolves `nginx-log-exporter:5531` at NGINX startup, but `docker-compose.local.yml` does not define `nginx-log-exporter` (or `cf-exporter`). Confirm whether `make up` currently fails on NGINX startup and if those services should be added to `docker-compose.local.yml`.
- **Empty `ADMIN_SECRET` Fail-Open**: `controllers/api_key_controller.go:15-23` allows `/admin/keys` requests with an empty `X-Admin-Secret` header if `$ADMIN_SECRET` is unset. Confirm whether this should fail closed when unset.
- **Public Scrape Routes & API Key Enforcement**: `middleware.APIKeyAuth` is commented out (`main.go:132`), leaving `GET /api/*/scrape` endpoints (`routes/player_*_routes.go:14`) reachable without auth unless blocked at Cloudflare/Traefik. Confirm whether scrape triggers should be admin-guarded or disabled in production.
- **Production Domain & Branch Drift**: `README.md:11,274` references `https://nba.turbo-data.com` and Coolify branch `shooting`, while `docker-compose.yml:80`, `Makefile:15`, and `test/run_suite.sh:30` target `https://nba.space-city.dev` on active branch `grafana`. Confirm the canonical production domain and deployment branch.
- **Hardcoded Import Parameters & Local `import.go` Diff**: `import.go` hardcodes season `2027`, box score start date `2026-11-20` (uncommitted local edit), and 52 shot-chart player IDs (`import.go:15-158`), while `main.go:60-80` toggles importers via comments. Confirm if CLI flags are planned and whether the uncommitted `import.go` diff should be committed.
- **Hardcoded Grafana Admin Password**: `GF_SECURITY_ADMIN_PASSWORD=testing` is committed in `docker-compose.yml:112` and `docker-compose.local.yml:121`. Confirm whether production overrides this in Coolify.
- **API v1 Redesign Timeline**: `docs/superpowers/specs/2026-11-04-api-v1-query-redesign-design.md` defines a v1 redesign not yet reflected in `routes/` or `controllers/`. Confirm target timeline.

## Starting points
- **Add or modify an API endpoint**: Register route + `EdgeCache` tier in `routes/`, implement filtering/DTO logic in `controllers/`, and regenerate Swagger with `swag init -g main.go -o docs`.
- **Update scrapers or ingestion windows**: Adjust HTML selectors/upserts in `services/`, configure seasons/date ranges in `import.go`, and toggle active steps in `main.go:53-83`.
- **Change database schema**: Edit structs/indexes in `models/`, ensure the model is listed in `modelsToMigrate` (`config/database.go:115-126`), and run `go run . import-data`.
- **Tune caching or rate limits**: Inspect `utils/middleware/edge_cache.go`, `utils/middleware/rate_limiter.go`, and `nginx/nginx.conf`.
- **Modify metrics or dashboards**: Edit API/DB metrics in `utils/metrics/metrics.go`, Cloudflare polling in `cmd/cfexporter/main.go`, NGINX log relabeling in `nginx/nginxlog-exporter.yml`, scrape jobs in `prometheus/prometheus.yml`, and dashboards in `grafana/dashboards/`.
