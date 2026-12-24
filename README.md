# Way of working

This repository is read-only, click on "Use this template" => "Create a new repository" and work on your copy just as you would on a live one. \
Please make sure the first commit on your repo is the fresh copy of the original repository, please start your work from the second commit only. \
Once you are satisfied with your work, please send your public repository url to the hiring manager.

# Hiring instructions

Please refer to [these instructions](INSTRUCTIONS.md). How each item was handled, and why, is in [docs/DECISIONS.md](docs/DECISIONS.md).

# Ads API

A small Go HTTP API around a single domain: *ads* (classified ads). Reads dominate (the listing and the detail of an ad), writes are rare.

## Requirements

- Docker with the Compose plugin. Go is **not** needed locally: every `make` target runs in a container. (Go 1.26 or later if you prefer a local toolchain.)

## Launching the stack

```bash
docker compose up -d --build     # or: make up
```

This starts PostgreSQL, the fake users service and the `ads` API on <http://localhost:8080>. The schema is migrated and the sample ads are loaded on start.

| URL | What |
|---|---|
| <http://localhost:8080/docs> | Swagger UI (interactive documentation) |
| <http://localhost:8080/openapi.yaml> | OpenAPI 3 document |
| <http://localhost:8080/health> · `/ready` | Liveness · readiness (checks the database) |
| <http://localhost:9090/metrics> | Prometheus metrics (own port: keep it private) |

## Model

- **ad**: title, price (stored in cents), photo URL, owner, dates. A deleted ad is hidden, not destroyed.
- **user**: id (UUID) and nickname, owned by the users service.

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/ads` | no | List ads: filters, sort, cursor pagination |
| `GET` | `/ads/{id}` | no | One ad, with the owner's `username` |
| `POST` | `/ads` | yes | Create an ad (5 per rolling 24 hours and per user) |
| `PATCH` | `/ads/{id}` | yes | Update an ad (owner only) |
| `DELETE` | `/ads/{id}` | yes | Delete an ad (owner only) |
| `POST` | `/ads/import` | yes | Bulk import: all or nothing, replayable |

```bash
# List: filters title, user_id, min_price / max_price (euros) or min_price_cents / max_price_cents,
# sort = newest (default) | price_asc | price_desc, limit (default 20, max 100), cursor
curl -s 'http://localhost:8080/ads?title=bike&min_price=10&sort=price_asc&limit=20'
curl -s 'http://localhost:8080/ads?limit=20&cursor=<next_cursor from the previous page>'

# One ad
curl -s http://localhost:8080/ads/1

# Create (price in euros; the deprecated price_cents still works). Idempotency-Key makes a retry safe.
curl -s -X POST http://localhost:8080/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Idempotency-Key: 6f1c2f0e-publish-bike' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Mountain bike","price":120.50,"photo_url":"https://example.com/photos/bike.jpg"}'

# Update / delete
curl -s -X PATCH  http://localhost:8080/ads/1 -H 'Authorization: 00000000-0000-0000-0000-000000000002' -d '{"price":99}'
curl -s -X DELETE http://localhost:8080/ads/1 -H 'Authorization: 00000000-0000-0000-0000-000000000002'

# Bulk import (replaying the same Idempotency-Key never creates the ads twice)
curl -s -X POST http://localhost:8080/ads/import \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' -H 'Idempotency-Key: import-1' \
  -d '{"ads":[{"title":"a","price":10,"photo_url":"https://example.com/a.jpg"}]}'
```

`GET /ads` returns `{"ads": [...], "next_cursor": "..."}`: pass `next_cursor` back as `cursor` (same filters, same `sort`) for the next page; it is absent on the last page.

**Errors** are `application/problem+json` ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)): `{"status": 429, "code": "quota_exceeded", "detail": "...", "retry_after_seconds": 5400}`. Switch on `code`.

**Price.** `price` is in euros (float), `price_cents` is deprecated and kept so that existing clients keep working. Amounts are stored and computed in cents; decimals are rounded to the nearest cent.

## Authentication

To pass authentication information to a call, simply add the `Authorization` header with the user ID (a UUID) in plain text. It will be extracted by the service, which rejects anything that is not a UUID with `401`.

```
Authorization: 00000000-0000-0000-0000-000000000001
```

There is no token: this is the contract of the exercise. In production this must be replaced by a signed token (JWT) validated by the service or its gateway.

## Configuration

All settings are environment variables (defaults in `ads/internal/cmd/ads-api/config.go`).

| Variable | Default | Purpose |
|---|---|---|
| `HTTP_ADDR` | `:8080` | Listen address |
| `DATABASE_URL` | local postgres | PostgreSQL connection string |
| `DB_MAX_OPEN_CONNS` / `DB_MAX_IDLE_CONNS` | `10` / `5` | Connection pool |
| `MIGRATE_ON_START` | `true` | Apply pending migrations on start |
| `SEED_DATA` | `false` | Load sample ads into an empty table (local only; compose sets it) |
| `IDENTITY_URL` / `IDENTITY_TIMEOUT` | `http://localhost:8081` / `2s` | Users service |
| `USER_CACHE_TTL` | `5m` | In-memory cache of nicknames |
| `RATE_LIMIT_RPS` / `RATE_LIMIT_BURST` | `50` / `100` | Per client IP. `0` disables |
| `RATE_LIMIT_TRUSTED_PROXIES` | empty | CIDRs whose `X-Forwarded-For` is believed |
| `CORS_ALLOWED_ORIGINS` | empty | Browser origins allowed (comma separated). Empty = same-origin only |
| `TLS_CERT_FILE` / `TLS_KEY_FILE` | empty | Serve HTTPS. Leave empty behind a TLS-terminating load balancer |
| `METRICS_ADDR` | `:9090` | Prometheus endpoint, empty disables |
| `PURGE_INTERVAL` | `1h` | Background clean-up frequency |
| `IMPORT_KEY_RETENTION` | `168h` | How long an `Idempotency-Key` stays replayable |
| `DELETED_AD_RETENTION` | `720h` | How long a deleted ad is kept, hidden, before removal |

## Development

```bash
make test               # unit tests
make race               # unit tests with the race detector
make cover              # fails below 85% statement coverage (unit tests only; ~95% today)
make test-integration   # tests against a real PostgreSQL (starts and stops one)
make lint               # golangci-lint
make vuln               # govulncheck
make loadtest           # k6, reads dominate (rate limit off)
make help
```

CI (`.github/workflows/ci.yml`) runs the unit tests with `-race`, the integration tests, the linter, `govulncheck` and a Trivy scan of the image.

## Privacy

The service stores user identifiers (UUIDs) next to ads, quota records and import records, and no other personal data. Logs contain a request id, method, route, status and duration: neither the user id nor the query string. Retention is bounded by the purge job (quota records ~25 h, import records 7 days, deleted ads 30 days). To erase a user:

```sql
DELETE FROM ads WHERE user_id = '<uuid>';
DELETE FROM ad_publications WHERE user_id = '<uuid>';
DELETE FROM import_batches WHERE user_id = '<uuid>';
```

## Operating notes

- Run behind a load balancer that terminates TLS, set `RATE_LIMIT_TRUSTED_PROXIES` to its network, and do not publish port 9090.
- Migrations are versioned (goose) and applied by the first instance that starts; others wait for it. A database created before migrations were versioned must be baselined once (`goose` table) or recreated.
- Scaling out: the rate limit and the user cache are per instance. A shared cache (Redis) and a gateway-level limit are the next step if one instance is not enough.
