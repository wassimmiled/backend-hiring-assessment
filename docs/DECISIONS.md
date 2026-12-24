# Decisions

How each item of [INSTRUCTIONS.md](../INSTRUCTIONS.md) was handled, what was traded off, and what comes next. The service is user facing, reads dominate writes, and the code is meant to be shippable.

## 1. `GetAdByID` did not work

**Cause.** The use case called the DAO with a hard-coded id `0` instead of the requested one. Its unit tests used `mock.Anything` for the id, which is why they passed.

**Fix.** Pass the id; the tests now assert the exact id. The commented-out legacy implementation (`// TODO: remove this code`) is gone.

## 2. Delete an ad

`DELETE /ads/{id}`, use case, DAO method. Decisions that were not in the brief:

- **Owner only.** Anyone could otherwise delete anyone's ad.
- **404, not 403, for someone else's ad.** Telling "exists but not yours" from "does not exist" lets anybody probe which ads exist. Also, it is a single `UPDATE ... WHERE id AND user_id`, with no read-then-write race.
- **Soft delete** (`deleted_at`): reversible and auditable. A job removes the row for good after 30 days.

## 3. `username` on `GET /ads/{id}`

Resolved with the provided `users.UserClient`. The read path is the hot one, so:

- **A failing user service must not fail the read.** The ad is served without `username` (a warning is logged).
- **Cache** of nicknames in memory (TTL 5 min), with concurrent lookups of the same user **shared** (singleflight) and failures remembered for 10 s, so that a degraded user service is not called once per request.
- Not done: a shared cache (Redis). The `UserClient` interface makes it a drop-in replacement once there are several instances.

## 4. `price_cents` → `price` (float): "what do you do?"

Renaming a field of a public API breaks every client that has not shipped yet (web releases daily, mobile apps stay in the wild for months), and a float is a poor way to carry money (`0.1 + 0.2`).

What was done:

- **Expand, then contract.** Responses carry both `price` (euros) and `price_cents` (deprecated, documented as such); requests accept either (both must agree, otherwise 400). Nothing breaks. Once the clients have moved (measurable: no request uses `price_cents`), remove it.
- **Money stays an integer number of cents** in the database and in the code; the conversion and the rounding to the nearest cent live at the HTTP edge only (`19.99` → `1999`, never `1998`).
- Prices can also be filtered in euros (`min_price`, `max_price`).

To tell the stakeholders: the rename is delivered without a breaking change, and `price_cents` has a removal date they decide.

## 5. Bulk import: fails sometimes, duplicates on retry

**Cause.** The import created the ads one by one, each in its own transaction. A failure in the middle left a partial import, and the retry created the first ads again.

**Fix.**

- **All or nothing.** One transaction per import: a failure leaves nothing behind, so the retry is safe by construction.
- **Replayable.** An optional `Idempotency-Key` header records the result: replaying the same key returns the same ids and creates nothing; the same key with another payload is a 422. Concurrent requests with one key are serialized by the primary key of `import_batches`, so exactly one creates the ads.
- **Bounded.** At most 1000 ads and 4 MiB per import.

Limit: without the header a client that lost the response cannot know whether its import went through, hence the header should be required by clients (it is optional so as not to break existing ones).

## 6. Quota: 5 ads per rolling 24 hours on `POST /ads`

- **Rolling window, not a calendar day**: the user can publish again as soon as the oldest of their last five publications is 24 h old. The `429` carries the exact `Retry-After`.
- **A dedicated log (`ad_publications`)** rather than counting rows of `ads`: bulk imports must not count (separate process, per the brief), and deleting an ad must not refund its quota (otherwise publish/delete loops defeat it).
- **Race-free.** Check, insert and log run in one transaction under a per-user advisory lock: 12 concurrent requests yield exactly 5 ads (covered by an integration test against PostgreSQL).
- `POST /ads` also accepts an `Idempotency-Key`, so that a client retrying after a timeout neither creates a second ad nor spends more quota.

## What else was improved

| Area | Change |
|---|---|
| Security | UUID-only user ids (`401` instead of a `500`), field validation (https photo URL, lengths, price bounds), body size limits, no ad probing, escaped `LIKE` wildcards, security headers, per-IP rate limit (trusted proxies aware), CORS allow-list, optional TLS, server timeouts, non-root minimal image |
| Performance | Cursor pagination (no `COUNT`, no `OFFSET`), indexes for every order, trigram index for the title search, `Cache-Control` + `ETag`/`304`, singleflight user lookups, configurable pool |
| Operations | Versioned migrations, `/health` vs `/ready`, request ids and structured logs, Prometheus metrics, purge job, graceful shutdown |
| API | `PATCH`, sorting, RFC 9457 errors, OpenAPI served at `/docs` and tested against the routes |
| Quality | Unit tests with `-race`, integration tests on PostgreSQL, golangci-lint, govulncheck, CI, k6 script |

## Not done, on purpose

- **Real authentication (JWT).** The exercise defines the `Authorization: <user id>` contract. The seam is `middleware.RequireAuth`.
- **Shared cache / global rate limit (Redis, gateway).** Needs infrastructure decisions; the per-instance versions are correct on one instance and degrade gracefully on several.
- **Distributed tracing (OpenTelemetry).** Needs a collector. Request ids and metrics are in place; tracing is the next step once there are several services in the path.
- **Full-text search.** The trigram index serves substring search well; `tsvector` is worth it only if relevance ranking becomes a requirement.
- **Foreign key from `ads.user_id` to users.** The users service is another system: an ad of an unknown user is not rejected by the database.
