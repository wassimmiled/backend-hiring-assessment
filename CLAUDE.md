# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go hiring-assessment repo (single module, Go 1.26) modelling a Leboncoin-style classified-ads service. `INSTRUCTIONS.md` holds the task list (fix `GetAdByID`, add delete, enrich with username, rename `price_cents`→`price`, make bulk import atomic/idempotent, 5-ads-per-rolling-24h quota on `POST /ads`). Treat the ads service as user-facing and read-heavy.

**Scope rules (from INSTRUCTIONS.md):** work under `/ads` and `/common` only. **Do not modify anything under `/users`.**

## Commands

Go is not installed locally: everything runs in a container (`make help` lists the targets).

```bash
docker compose up -d --build         # postgres + users-api + ads-api on :8080 (docs on /docs, metrics on :9090)
make test                            # unit tests            (make race: with the race detector)
make test-integration                # real PostgreSQL, build tag `integration`, needs TEST_DATABASE_URL
make cover                           # coverage gate: unit tests must cover at least 85% (scripts/coverage.sh)
make lint                            # golangci-lint (config in .golangci.yml); `make vuln` runs govulncheck
docker run --rm -v "$PWD":/app -v gocache:/go -w /app golang:1.26 go test ./ads/internal/cmd/ads-api/usecase -run TestCreateAd   # one package / test
```

Config is env-based, see the table in `docs/WORK.md` (`ads/internal/cmd/ads-api/config.go`).

## Architecture

Layered, with dependencies injected as function types:

- `ads/internal/cmd/ads-api/main.go` wires everything: Postgres DAO → usecases → `http.NewRouter(http.Usecases{...})`. New endpoints need a usecase wired here and in `http/router.go`.
- `http/` — handlers (one file per endpoint, with tests) and `router.go` (Go 1.22+ `ServeMux` patterns like `GET /ads/{adID}`). Write routes are wrapped in `middleware.RequireAuth`.
- `usecase/` — each usecase is a func type (`CreateAdFunc`, `GetAdByIDFunc`, …) built by a `NewXxxFunc(dao)` constructor that returns a struct method value.
- `dao/dao.go` — `Store` interface (CRUD), `DAO` (= `Store` + `Begin`), `Tx` (= `Store` + `Commit`/`Rollback`; `Rollback` after `Commit` is a no-op, so `defer tx.Rollback()` is safe). Sentinel errors (`ErrNotFound`, `ErrUnknownOwner`) live here. Implementations: `dao/postgres` (pgx) and `dao/mock` (hand-written mock; update it when changing the interfaces).
- `domain/` — `Ad`, `AdID`, `UserID` types. `specs/openapi.yaml` documents the API and should be kept in sync with handler changes.
- Schema/seed: `dao/postgres/migrations/*.sql`, mounted into the postgres container's init dir (only run on a fresh volume).

Shared code:
- `common/middleware` — `RequireAuth` puts the user ID (plain-text `Authorization` header, no real auth) into the request context; read it with `UserIDFromRequest` (the `UserIDFromHeader` helper is deprecated).
- `common/httpserver` — server run/shutdown helper. `common/model` — shared ID types.
- `users/pkg` — `UserClient` interface (`ListUsers`, `GetUserByID`) with an HTTP implementation in `users/pkg/api` and a mock in `users/pkg/mock`; use this to resolve usernames. Read-only for this assessment.

## Behaviours worth knowing

How and why each INSTRUCTIONS.md item was handled is in `docs/WORK.md`. User-visible behaviour changes are tracked in `CHANGELOG.md`: add to it when a change can affect a client. Things that are easy to get wrong:

- **Money is cents everywhere.** The API exposes `price` (euros, float) and the deprecated `price_cents`; conversion and rounding live in `http/request.go`.
- **`GET /ads/{id}`** adds the owner's `username` through `users/pkg` wrapped in `usercache` (TTL, singleflight, failures remembered 10s). A failing user service degrades to an ad without username, never to an error.
- **Ownership failures are `404`, never `403`** (`DELETE`, `PATCH`): the SQL is `WHERE id AND user_id`, so ads cannot be probed. Deleting is a soft delete (`deleted_at`); every read filters it and the purge job removes old rows.
- **`POST /ads`**: 5 per rolling 24h and per user, counted in `ad_publications` (not in `ads`: imports must not count, deletions must not refund). Check, insert and log run in one transaction under `pg_advisory_xact_lock`. `Idempotency-Key` is honoured under the same lock. Over quota: `429` + `Retry-After`.
- **`POST /ads/import`** is all-or-nothing (one transaction) and replayable with `Idempotency-Key` (stored in `import_batches`, keys prefixed `import:`; creation keys use `ad:`). It does not go through `CreateAdFunc`.
- **Listing**: cursor (keyset) pagination, three orders (`newest`, `price_asc`, `price_desc`), ties broken by id. A cursor is only valid for the order it was made for. `searchNewest/PriceAsc/PriceDesc` in `postgres.go` number only the parameters they use: Postgres cannot type a placeholder a query does not mention (sqlmock cannot catch this, the integration tests do).
- **Handlers are thin** (`http/`): the request is read and checked by a `parse…`/`check…` function (`list_params.go`, `update_params.go`, `ad_input.go`), the use case is called, and every failure goes through `writeError` (`errors.go`), the only place that maps a failure to a problem. A mistake of the client is a `requestError` (`badRequest(code, detail)`).
- **Errors** are RFC 9457 problems written by `common/problem`; add a stable `code` for any new one. Ads are validated in `http/validation.go`.
- **Middleware** (`common/middleware`): `RequireAuth` (UUID only, lower-cased), request log + `X-Request-ID`, metrics (route *pattern* label), security headers, CORS, per-IP rate limit. Wiring order is in `main.go`.
- **Schema** is versioned with goose (`dao/postgres/migrations/NNN_*.sql`, `-- +goose Up/Down`, embedded, applied on start). Sample data is `dao/postgres/seed/seed.sql`, loaded only with `SEED_DATA=true`. `ads.user_id` has no foreign key, so `ErrUnknownOwner` never triggers against the real database.
- **Tests**: unit tests use `sqlmock` (`DAO{db: db}`, see `newMockDAO`); adding a method to `dao.Store` also requires `dao/mock`. `specs/specs_test.go` fails if a route is missing from `openapi.yaml`, so update the spec with the handler.
- A background job (`purge.go`) deletes expired quota records, import records and soft-deleted ads.
