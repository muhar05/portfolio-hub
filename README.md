# Portfolio Hub & Personal Link Tracker API

A lightweight, production-grade Go backend powering `go.muharferdiansyah.my.id` — combining a **Redis-cached recruiter link shortener & click tracker** with a **dynamic portfolio backend** (rate-limited contact form & tracked CV downloads).

Designed to run reliably alongside existing services on a constrained Linux VPS (total container memory cap **≤ 480 MB**).

## Architecture

```mermaid
flowchart LR
    Client["Browser / Recruiter"] -->|HTTPS 443| Caddy["Caddy Reverse Proxy"]
    Caddy -->|127.0.0.1:8080| API["Go API (chi + pgx + go-redis)"]
    API -->|Cache-aside & Rate Limit| Redis["Redis 7 (96 MB cap)"]
    API -->|Source of Truth| PG["PostgreSQL 16 (256 MB cap)"]
    API -->|Bounded Worker Pool| Worker["Async Workers"]
    Worker -->|Insert Click / CV Log| PG
    Worker -->|Real-time Alerts| TG["Telegram Bot API"]
```

## Key Engineering Highlights

- **Fast Redirect Path (`GET /:slug`):** Cache-aside Redis lookup (24h TTL) with PostgreSQL fallback, 60s negative caching against cache penetration, and graceful degradation if Redis is temporarily unavailable.
- **Bounded Async Worker Pool:** Click logging, CV download tracking, and Telegram notifications execute asynchronously via a fixed worker pool (`sync.WaitGroup` + graceful shutdown) so HTTP redirects never block and goroutines never leak.
- **Atomic Redis Rate Limiting:** `POST /api/contact` uses an atomic Redis Lua script (`INCR` + `PEXPIRE`) enforcing 3 requests per 15 minutes per IP, paired with a silent honeypot field to filter spam bots.
- **Privacy-Safe Analytics:** Visitor IPs are never stored in plaintext — only salted SHA-256 hashes (`ip_hash`) for unique visitor counts, plus lightweight User-Agent device/bot classification.
- **Constant-Time Admin Auth:** Admin endpoints validate `X-API-Key` using `crypto/subtle.ConstantTimeCompare`.
- **Self-Contained Binary:** Embedded SQL migrations (`embed.FS`) and interactive Swagger/OpenAPI 3.0 docs at `/docs`.

## API Endpoints

Interactive OpenAPI documentation is served at `GET /docs` (raw spec at `GET /docs/openapi.yaml`).

| Method | Path | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/healthz` | Public | Health check for PostgreSQL & Redis |
| `GET` | `/{slug}` | Public | Fast `302` redirect + async click tracking & Telegram alert |
| `POST` | `/api/contact` | Public | Submit portfolio contact message (Redis rate-limited) |
| `GET` | `/api/cv` | Public | Serve CV PDF & record download asynchronously |
| `POST` | `/api/links` | `X-API-Key` | Create a custom short link per company/application |
| `GET` | `/api/links` | `X-API-Key` | List all short links |
| `PATCH` | `/api/links/{slug}` | `X-API-Key` | Update short link & invalidate Redis cache |
| `DELETE` | `/api/links/{slug}` | `X-API-Key` | Delete short link & invalidate Redis cache |
| `GET` | `/api/analytics?days=30` | `X-API-Key` | Click, unique visitor, device, CV & contact stats |
| `GET` | `/api/contacts` | `X-API-Key` | List received contact form messages |

## Telegram Admin Bot Commands

When `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` are set, the service runs a lightweight long-polling bot locked strictly to your `TELEGRAM_CHAT_ID`:

- `/newlink <slug> <url|porto> [label...]` — Create a tracked short link directly from mobile (use `porto` as a shortcut for `https://muharferdiansyah.my.id`)
- `/links` — List active short links
- `/del <slug>` — Delete a short link & invalidate Redis cache
- `/stats [days]` — View clicks, unique visitors, CV downloads, and contact totals (default 30 days)
- `/digest` — Preview the automated weekly digest on demand (also sent automatically every Monday at 08:00 WIB)
- `/help` — Show available commands

## Local Development

### Prerequisites
- Go 1.24+
- Docker & Docker Compose

### Run Locally
```bash
cp .env.example .env

# 1. Start PostgreSQL & Redis locally (bound to 127.0.0.1 only)
make dev-deps

# 2. Run the Go API server (applies SQL migrations automatically)
make run
```

### Run Tests
```bash
# Unit tests with race detector
make test

# End-to-end integration tests (requires local Postgres & Redis running)
make test-integration
```

## Safe Production Deployment (Ubuntu VPS + Caddy + Tailscale)

1. **Install Docker Engine on the VPS** (without modifying Caddy, `tailscaled`, or other running services):
   ```bash
   curl -fsSL https://get.docker.com | sudo sh
   sudo usermod -aG docker $USER
   ```
2. **Clone & configure on the VPS:**
   ```bash
   sudo mkdir -p /opt/portfolio-hub && sudo chown $USER:$USER /opt/portfolio-hub
   git clone https://github.com/muhar05/portfolio-hub.git /opt/portfolio-hub
   cd /opt/portfolio-hub
   cp .env.example .env
   # Edit .env with strong random API_KEY, IP_HASH_SALT, POSTGRES_PASSWORD, and Telegram credentials
   ```
3. **Place your CV PDF** at `/opt/portfolio-hub/assets/cv/MUHAR_FERDIANSYAH.pdf` (mounted read-only into the container — update anytime without rebuilding).
4. **Start the stack** (API binds strictly to `127.0.0.1:8080`; Postgres & Redis remain internal-only):
   ```bash
   docker compose up -d --build
   curl -fsS http://127.0.0.1:8080/healthz
   ```
5. **Expose via existing Caddy:** Append [`deploy/Caddyfile.snippet`](deploy/Caddyfile.snippet) to `/etc/caddy/Caddyfile`, validate, and reload:
   ```bash
   sudo caddy validate --config /etc/caddy/Caddyfile
   sudo systemctl reload caddy
   ```
6. **Enable GitHub Actions Auto-Deploy (via Tailscale SSH):** Add the following repository secrets in GitHub:
   - `TS_OAUTH_CLIENT_ID` & `TS_OAUTH_SECRET` (Tailscale OAuth client with `tag:ci`)
   - `VPS_TAILSCALE_IP` (your VPS Tailscale IPv4)
   - `VPS_USER` (SSH username)
   - `VPS_SSH_KEY` (private SSH key authorized on the VPS)
   - `VPS_DEPLOY_DIR` (optional, defaults to `/opt/portfolio-hub`)
