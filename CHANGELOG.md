# Changelog

All the changes made to the service compared with the repository as it was handed over, in the format of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The detail of each task and the reasons are in [docs/WORK.md](docs/WORK.md).

## [Unreleased]

### Behaviour changes for API clients

These are the changes an existing client can notice. Each one is deliberate; the second column says what to do.

| What changed | Before | Now | What a client does |
|---|---|---|---|
| **`GET /ads` is paginated** | every matching ad, in no defined order | **20 ads by default** (`limit`, at most 100), newest first, with a `next_cursor` when more exist | follow `next_cursor` (pass it back as `cursor`, with the same filters and `sort`) until it is absent |
| **Updating or deleting someone else's ad answers `404`** | `DELETE` and `PATCH` did not exist | `404`, never `403`, whether the ad is not yours or does not exist | treat `404` as "not found or not yours". Answering `403` would let anybody probe which ads exist |
| **The `Authorization` header must be a UUID** | any non-empty text was accepted (and failed later with a `500`) | `401` unless it is a UUID | send the user id as a UUID |
| **Ads are validated** | nothing was checked | title 1 to 100 characters, `photo_url` an absolute `https` URL of at most 2048 characters, price between 0 and 100 000 000 € | fix the payload on `400` (`invalid_ad`, `invalid_price`) |
| **`POST /ads` has a quota** | unlimited | 5 per rolling 24 h and per user, `429` with `Retry-After` | wait for `Retry-After`; deleting an ad does not give quota back, bulk imports do not use it |
| **Errors are `application/problem+json`** | an empty body, only the status | `{"status", "code", "detail", …}` with a stable `code` | switch on `code`; the status codes themselves are unchanged |
| **Reads can be cached for 5 seconds** | no caching headers | `Cache-Control: public, max-age=5` and an `ETag` (`If-None-Match` → `304`) | nothing; an ad you have just changed can look stale for up to 5 s through a cache |
| **Per-IP rate limit** | none | 50 requests per second, bursts of 100, then `429` | back off on `429`; configurable (`RATE_LIMIT_RPS`) |
| **Bulk import is all or nothing** | ads created one by one, a failure left a partial import | one transaction, at most 1000 ads and 4 MiB, optional `Idempotency-Key` to replay safely | send an `Idempotency-Key`; a failed import can be retried as it is |
| **Request bodies are limited** | unbounded | 1 MiB (4 MiB for an import), `413` beyond | — |

Additive changes that need no action: `price` (euros, float) next to `price_cents` in the responses, `username` on `GET /ads/{id}`, the `price` field accepted on creation, and the filters `min_price` / `max_price`. **`price_cents` is deprecated, not removed:** it stays until no client uses it.

### Operations

- The database schema is applied by versioned migrations (goose) when the service starts (`MIGRATE_ON_START`). The sample ads are no longer part of the migrations: they are loaded into an empty table only with `SEED_DATA=true` (the compose file sets it). A database created before this change has to be baselined once, or recreated.
- New settings, all optional: `RATE_LIMIT_*`, `CORS_ALLOWED_ORIGINS`, `TLS_*`, `METRICS_ADDR`, `DB_MAX_*_CONNS`, `PURGE_INTERVAL`, `IMPORT_KEY_RETENTION`, `DELETED_AD_RETENTION`, `USER_CACHE_TTL`.
- The Prometheus metrics are served on their own port (`:9090`), which must not be exposed publicly.
- In `docker-compose.yml`, the database (5432), the metrics (9090) and the users service (8081) are published on the loopback only; just the API (8080) is reachable from the network.
- `/health` still tells that the process is alive; `/ready` also checks the database.
- A background job deletes the expired quota records, import records and soft-deleted ads.

### Added

- `PATCH /ads/{id}`, `DELETE /ads/{id}` (soft delete, owner only), `GET /ads` sorting (`newest`, `price_asc`, `price_desc`) and cursor pagination.
- `Idempotency-Key` on `POST /ads` and on `POST /ads/import`.
- Interactive documentation on `/docs` and the OpenAPI document on `/openapi.yaml`.
- Optional TLS, CORS allow-list, trusted proxies for the rate limit, request ids in the logs and the response (`X-Request-ID`).
- Database constraints on price, title and photo URL; indexes for every listing order and for the title search.

### Fixed

- `GET /ads/{id}` returned nothing: it asked the database for ad `0` instead of the requested one.
- A bulk import that failed halfway left a partial import, and retrying it created the first ads twice.
- A non-UUID user id caused a `500` from the database instead of a `401`.
- The title search treated `%` and `_` as wildcards.

### Security

- No known vulnerability in the dependencies, the standard library or the container image (`govulncheck`, Trivy), which now runs as an unprivileged user.
- Security headers, server timeouts, request size limits, and a `404` for other people's ads so that ads cannot be probed.

### Not changed on purpose

- **Authentication stays the header contract of the exercise** (`Authorization: <user id>`). In production it must be a signed token (JWT): the seam is `middleware.RequireAuth`.
- **There is no foreign key from `ads.user_id` to users:** the users are owned by another service. Checking that an owner exists would make every write depend on that service, so it was left out.
