# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go hiring-assessment repo (single module, Go 1.26) modelling a Leboncoin-style classified-ads service. `INSTRUCTIONS.md` holds the task list (fix `GetAdByID`, add delete, enrich with username, rename `price_cents`→`price`, make bulk import atomic/idempotent, 5-ads-per-rolling-24h quota on `POST /ads`). Treat the ads service as user-facing and read-heavy.

**Scope rules (from INSTRUCTIONS.md):** work under `/ads` and `/common` only. **Do not modify anything under `/users`.**

## Commands

```bash
docker compose up -d                 # postgres (migrations auto-applied) + ads-api on :8080
go build ./...
go test ./...                        # all tests (DAO tests use go-sqlmock, no DB needed)
go test ./ads/internal/cmd/ads-api/usecase -run TestCreateAd   # single package / test
go run ./users/internal/cmd/users-api   # fake users service on :8081 (commented out in docker-compose.yml)
```

Config is env-based (`ads/internal/cmd/ads-api/config.go`): `HTTP_ADDR`, `DATABASE_URL`, `IDENTITY_URL` (default `http://localhost:8081`), `IDENTITY_TIMEOUT`.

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

- `GET /ads/{id}` enriches the ad with the owner's `username` through `users/pkg` wrapped in `usercache` (TTL `USER_CACHE_TTL`). A failing user service degrades to an ad without username, never to an error.
- Amounts are stored and handled in cents everywhere. The API exposes `price` (euros, float) and the deprecated `price_cents`; conversion and rounding live in `http/request.go`. Keep both until clients have migrated.
- `POST /ads/import` is all-or-nothing (single transaction) and replayable with an `Idempotency-Key` header (recorded in `import_batches`). It does not go through `CreateAdFunc`.
- `POST /ads` is limited to 5 ads per rolling 24h per user. It uses its own `ad_publications` log (so deletions do not refund the quota and imports do not count) and a per-user advisory lock taken in the creation transaction. Over quota: `429` + `Retry-After`.
- `DELETE /ads/{adID}` deletes in one query restricted to the owner; an ad owned by someone else is reported as `404` (not `403`) so ads cannot be probed.
- `RequireAuth` rejects anything that is not a UUID (`401`) and lower-cases it. Ad fields are validated in `http/validation.go` (title length, `https` photo URL, price bounds) and bodies are size-limited (`413`).
- Reads are cacheable (`Cache-Control` + `ETag`/`304`) and the title search is backed by a trigram index; `%`/`_` in a search are escaped. `usercache` shares concurrent lookups (singleflight) and remembers failures for 10s.
- `main.go` wraps the router with request logging (`X-Request-ID`), security headers and a per-IP rate limit (`RATE_LIMIT_RPS`/`RATE_LIMIT_BURST`, `0` disables). `/health` is liveness, `/ready` pings the database. A background job purges `ad_publications` and `import_batches` (`PURGE_INTERVAL`, `IMPORT_KEY_RETENTION`).
- Lint: `docker run --rm -v "$PWD":/app -v gocache:/go -w /app golangci/golangci-lint:latest golangci-lint run ./...` (config in `.golangci.yml`). There is no JavaScript here, so no ESLint.
- Migrations only run on a fresh postgres volume (`docker compose down -v` to re-apply). `ads.user_id` has no foreign key, so `ErrUnknownOwner` never triggers against the real database.
- Postgres tests use `sqlmock` with `DAO{db: db}`; match the existing `newMockDAO` pattern. Adding a method to `dao.Store` also requires updating `dao/mock`.
- Go is not required locally: `docker run --rm -v "$PWD":/app -v gocache:/go -w /app golang:1.26 go test ./...`.
