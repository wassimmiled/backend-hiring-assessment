# Work done, task by task

This document reports, for each item of [INSTRUCTIONS.md](../INSTRUCTIONS.md), what was wrong or missing, **how it was done**, and **what is well implemented** (with the test that proves it). It then lists what was added beyond the six items, the evidence of quality, the known limits, and the reference to run and operate the service.

The service is user facing and read-heavy, so the choices below favour: reads that never fail for a secondary reason, writes that are correct under concurrency, and an API that clients can keep using while it evolves.

| # | Task | Commit | Verified by |
|---|---|---|---|
| 1 | `GetAdByID` does not work | [`ff5cc61`](https://github.com/wassimmiled/backend-hiring-assessment/commit/ff5cc61) | unit tests assert the exact id |
| 2 | Delete an ad | [`a832bdf`](https://github.com/wassimmiled/backend-hiring-assessment/commit/a832bdf) | unit + integration (ownership, soft delete) |
| 3 | `username` from the user service | [`5f4fbf5`](https://github.com/wassimmiled/backend-hiring-assessment/commit/5f4fbf5) | unit + integration, failure mode tested |
| 4 | `price_cents` → `price` (float) | [`28c7613`](https://github.com/wassimmiled/backend-hiring-assessment/commit/28c7613) | unit (conversion, rounding, disagreement) |
| 5 | Bulk import fails and duplicates | [`d6fc9c1`](https://github.com/wassimmiled/backend-hiring-assessment/commit/d6fc9c1) | integration on PostgreSQL (atomic, replay, concurrency) |
| 6 | 5 ads per rolling 24 h | [`0378d9c`](https://github.com/wassimmiled/backend-hiring-assessment/commit/0378d9c) | integration on PostgreSQL (12 concurrent requests) |

The six commits are the first version of each task. Later commits refined them (soft delete, error format, idempotency, validation); the descriptions below are the **final** behaviour.

---

## 1. `GetAdByID` does not work

**Cause.** The use case called the DAO with a hard-coded id `0` instead of the requested one, so it could never find anything. Its tests passed anyway: they matched the id with `mock.Anything`.

**How it was done.**
- The requested id is passed to the DAO.
- The tests now assert the exact id, so the same bug cannot hide again.
- The commented-out legacy implementation (`// TODO: remove this code`) was removed.
- An inverted assertion in the DAO mock test (`require.Error` where a success is configured) was fixed.

**Well implemented.** The bug is fixed at its cause and the test that missed it is tightened, not just the code. Covered by `usecase/get_ad_by_id_test.go`.

## 2. Delete an ad

**How it was done.** `DELETE /ads/{adID}`, a `DeleteAdFunc` use case and a `DeleteAd` DAO method, following the existing layering.
- **Authenticated, owner only.** Anyone could otherwise delete anyone's ad.
- **`404` rather than `403` for someone else's ad.** Telling "not yours" from "does not exist" would let anybody probe which ads exist. It is also one atomic `UPDATE … WHERE id = $1 AND user_id = $2`: no read-then-write race.
- **Soft delete** (`deleted_at`): the ad disappears from every read but can be restored or audited; a background job removes it for good after 30 days (`DELETED_AD_RETENTION`).

**Well implemented.** Ownership is enforced in the SQL itself, not only in the handler. Covered by unit tests (use case, handler, DAO) and by the integration test `TestUpdateAndDeleteAreRestrictedToTheOwner`, which also checks that the row is still there, flagged.

## 3. `username` on `GET /ads/{id}`

**How it was done.** The use case now receives the provided `users.UserClient` and returns the ad with the owner's nickname (`AdDetails`). Because this is the hottest endpoint:
- **A failing user service never fails the read.** The ad is served without `username` and a warning is logged.
- **Cache of nicknames** in memory (`USER_CACHE_TTL`, 5 min). Concurrent lookups of the same user **share one call** (singleflight), and a failure is remembered for 10 s so that a degraded user service is not called once per request.
- `users-api` is enabled in `docker-compose.yml` so the feature works locally. Nothing under `/users` was touched.

**Well implemented.** Degradation is explicit and tested (`usecase/get_ad_by_id_test.go`: user service down), and the cache is tested for expiry, failure memory, bounded size and the shared call (`usercache/cache_test.go`, 20 concurrent lookups → 1 call).

## 4. `price_cents` → `price` in float: "what do you do?"

**Reasoning.** Renaming a field of a public API breaks every client that has not shipped yet (the web releases daily, mobile apps stay in the wild for months), and a float is a poor way to carry money (`0.1 + 0.2`).

**How it was done: expand, then contract.**
- Responses carry **both** `price` (euros, float) and `price_cents` (marked deprecated in the OpenAPI document). Nothing breaks.
- Requests accept either; sending both with different values is a `400`.
- **Money stays an integer number of cents** in the database and in the code. The conversion lives at the HTTP edge only and rounds to the nearest cent (`19.99` → `1999`, never `1998`).
- Prices can also be filtered in euros (`min_price`, `max_price`).

**Well implemented.** The stakeholders get their `price` immediately and the removal of `price_cents` becomes a date they choose, once no client uses it. Covered by `http/price_test.go` (conversion, rounding, disagreement) and the handler tests.

## 5. Bulk import: fails sometimes, duplicates on retry

**Cause.** The import created the ads one by one, each in its own transaction. A failure in the middle left a partial import, and the user's retry created the first ads again.

**How it was done.**
- **All or nothing:** one transaction per import. A failure leaves nothing behind, so a retry is safe by construction.
- **Replayable:** an optional `Idempotency-Key` header records the result (`import_batches`). Replaying the same key returns the same ids and creates nothing; the same key with another payload is a `422`. Concurrent requests with one key are serialized by the primary key, so exactly one creates the ads.
- **Bounded:** at most 1000 ads and 4 MiB per import; every ad is validated like a manual creation.

**Well implemented.** Both symptoms of the report (failure *and* duplicates) are fixed, and the concurrent case is tested against a real PostgreSQL: `TestImportIsAtomic`, `TestImportReplayIsIdempotent`, `TestConcurrentImportsWithTheSameKeyCreateOnce` (8 simultaneous requests, one answer, 2 ads). Limit: without the header, a client that lost the response cannot know whether its import went through, hence the header should be required by clients.

## 6. At most 5 ads per rolling 24 hours on `POST /ads`

**How it was done.**
- **Rolling window**, not a calendar day: the user can publish again as soon as the oldest of their last five publications is 24 h old. The `429` carries the exact `Retry-After` (and `retry_after_seconds` in the body).
- **A dedicated log (`ad_publications`)** rather than counting the rows of `ads`: bulk imports must not count (separate process, per the instructions), and deleting an ad must not refund its quota, otherwise a publish/delete loop would defeat the limit.
- **Race-free:** the check, the insert and the log run in one transaction under a per-user advisory lock (`pg_advisory_xact_lock`).
- `POST /ads` also accepts an `Idempotency-Key`: a client retrying after a timeout neither creates a second ad nor spends more quota.

**Well implemented.** The hard part of a quota is concurrency, and it is tested for real: `TestQuotaHoldsUnderConcurrency` sends 12 simultaneous requests and gets exactly 5 ads; `TestQuotaIgnoresImportsAndIsNotRefundedByDeletion` proves the two rules above.

---

## Beyond the six items ("improve what seems appropriate")

| Area | What was done |
|---|---|
| **Security** | user ids must be UUIDs (`401` instead of a `500` from the database), field validation (https photo URL, title length, price bounds), request size limits, ads of others cannot be probed, `LIKE` wildcards escaped, security headers, per-IP rate limit (trusted-proxy aware), CORS allow-list, optional TLS, server timeouts, minimal non-root image kept free of known vulnerabilities, the documentation page pinned to an exact Swagger UI version and checked with Subresource Integrity, the database, the metrics and the users service published on the loopback only in the compose file, a `.gitignore` that keeps secrets and build output out of the repository |
| **Performance** | cursor pagination (no `COUNT`, no `OFFSET`), three sort orders each backed by an index, trigram index for the title search, `Cache-Control` + `ETag`/`304` on reads, shared user lookups, configurable pool |
| **API** | `PATCH /ads/{id}`, sorting, errors as RFC 9457 `application/problem+json` with a stable `code`, OpenAPI served at `/docs` and checked by a test against the routes |
| **Operations** | versioned migrations (goose) with the sample data kept apart, `/health` (alive) vs `/ready` (database), request ids and structured logs, Prometheus metrics on a private port, background purge, graceful shutdown |
| **Quality** | unit and integration tests, race detector, coverage gate, `golangci-lint`, `govulncheck`, Trivy image scan, k6 load test, CI, thin handlers (the request is read and checked by small functions, every failure goes through one `writeError`) and a doc comment on every package |

## Evidence

Measured on the final code:

| | |
|---|---|
| Tests | **312** tests and sub-tests, 0 failure (unit and integration, race detector on) |
| Integration | 11 tests against a real PostgreSQL: quota and idempotency under concurrency, atomic import, pagination exact in every order, ownership, soft delete, constraints, purge |
| Coverage | **96%** of the statements of `ads/` and `common/` with the unit tests alone; `make cover` fails below 85% and runs in the CI |
| Static analysis | `golangci-lint` 0 issue, `govulncheck` 0 vulnerability, Trivy 0 HIGH/CRITICAL on the image |
| Load (k6, local machine, 100 ads) | ~7 700 requests/s, p95 13.7 ms, 0% errors with 40 readers and 2 writers |

The coverage excludes the hand-written DAO mock, the OpenAPI package (no statements) and the integration package. What is left uncovered is mostly the start-up function `run`, which needs a real database. Unit tests with `sqlmock` cannot prove the SQL itself: this is what the integration tests are for, and they caught a real defect (a placeholder that PostgreSQL could not type in one sort order).

## Known limits and what was left out

- **Authentication** is the header contract of the exercise (`Authorization: <user id>`); in production it must be a signed token (JWT). The seam is `middleware.RequireAuth`.
- **Per-instance state**: the rate limit and the nickname cache live in memory. A shared cache (Redis) and a gateway-level limit are the next step if one instance is not enough.
- **Distributed tracing** (OpenTelemetry) needs a collector; request ids and metrics are in place.
- **Full-text search** was not added: the trigram index serves substring search; `tsvector` is worth it only if relevance ranking becomes a requirement.
- **No foreign key** from `ads.user_id` to users: the users service is another system, and checking the owner on every write would make writes depend on it. It could be an opt-in check through the users client.
- **Behaviour changes for clients** (the listing is capped at 20 ads by default, updating or deleting someone else's ad answers `404`, and a few more) are listed with what a client has to do in [CHANGELOG.md](../CHANGELOG.md).
- The load test uses a small data set on a laptop: it shows no regression, not a capacity figure.

---

## Reference

### Running it

```bash
docker compose up -d --build     # or: make up
```

PostgreSQL, the fake users service and the API start on <http://localhost:8080> (schema migrated, sample ads loaded). Go is **not** needed locally: every `make` target runs in a container.

| URL | What |
|---|---|
| <http://localhost:8080/docs> | Swagger UI |
| <http://localhost:8080/openapi.yaml> | OpenAPI 3 document |
| <http://localhost:8080/health> · `/ready` | liveness · readiness (checks the database) |
| <http://localhost:9090/metrics> | Prometheus metrics (own port, keep it private) |

```bash
make test               # unit tests
make race               # unit tests with the race detector
make cover              # fails below 85% statement coverage
make test-integration   # real PostgreSQL, started and stopped for you
make lint               # golangci-lint
make vuln               # govulncheck
make loadtest           # k6, reads dominate (rate limit off)
```

### API

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/ads` | no | list: filters `title`, `user_id`, `min_price`/`max_price` (euros) or `min_price_cents`/`max_price_cents`; `sort` = `newest` (default) \| `price_asc` \| `price_desc`; `limit` (default 20, max 100); `cursor` |
| `GET` | `/ads/{id}` | no | one ad, with the owner's `username` |
| `POST` | `/ads` | yes | create (5 per rolling 24 h and per user); optional `Idempotency-Key` |
| `PATCH` | `/ads/{id}` | yes | update title, price, photo (owner only) |
| `DELETE` | `/ads/{id}` | yes | delete (owner only) |
| `POST` | `/ads/import` | yes | bulk import, all or nothing; optional `Idempotency-Key` |

`GET /ads` returns `{"ads": [...], "next_cursor": "..."}`; pass `next_cursor` back as `cursor` (same filters, same `sort`). Errors are `application/problem+json`: `{"status": 429, "code": "quota_exceeded", "detail": "...", "retry_after_seconds": 5400}`; switch on `code`. Authentication is `Authorization: <user id>` where the id is a UUID.

```bash
curl -s 'http://localhost:8080/ads?title=bike&min_price=10&sort=price_asc&limit=20'
curl -s -X POST http://localhost:8080/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Idempotency-Key: publish-bike-1' \
  -d '{"title":"Mountain bike","price":120.50,"photo_url":"https://example.com/photos/bike.jpg"}'
```

### Configuration

Environment variables, defaults in `ads/internal/cmd/ads-api/config.go`.

| Variable | Default | Purpose |
|---|---|---|
| `HTTP_ADDR` | `:8080` | listen address |
| `DATABASE_URL` | local postgres | connection string |
| `DB_MAX_OPEN_CONNS` / `DB_MAX_IDLE_CONNS` | `10` / `5` | connection pool |
| `MIGRATE_ON_START` | `true` | apply pending migrations on start |
| `SEED_DATA` | `false` | load sample ads into an empty table (local only; compose sets it) |
| `IDENTITY_URL` / `IDENTITY_TIMEOUT` | `http://localhost:8081` / `2s` | users service |
| `USER_CACHE_TTL` | `5m` | nickname cache |
| `RATE_LIMIT_RPS` / `RATE_LIMIT_BURST` | `50` / `100` | per client IP, `0` disables |
| `RATE_LIMIT_TRUSTED_PROXIES` | empty | CIDRs whose `X-Forwarded-For` is believed |
| `CORS_ALLOWED_ORIGINS` | empty | browser origins allowed, empty = same-origin only |
| `TLS_CERT_FILE` / `TLS_KEY_FILE` | empty | serve HTTPS (leave empty behind a TLS-terminating load balancer) |
| `METRICS_ADDR` | `:9090` | Prometheus endpoint, empty disables |
| `PURGE_INTERVAL` | `1h` | background clean-up |
| `IMPORT_KEY_RETENTION` | `168h` | how long an import `Idempotency-Key` stays replayable |
| `DELETED_AD_RETENTION` | `720h` | how long a deleted ad is kept before removal |

### Privacy and operating notes

- The service stores user ids (UUIDs) next to ads, quota records and import records, and no other personal data. Logs hold a request id, method, route, status and duration: neither the user id nor the query string. The purge job bounds retention (quota records ~25 h, import records 7 days, deleted ads 30 days). To erase a user, delete their rows from `ads`, `ad_publications` and `import_batches`.
- Run behind a load balancer that terminates TLS, set `RATE_LIMIT_TRUSTED_PROXIES` to its network, and do not publish port 9090.
- Migrations are applied by the first instance that starts; the others wait for it. A database created before migrations were versioned must be baselined once, or recreated.
