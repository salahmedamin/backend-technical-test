# Ads API: Leboncoin backend technical test

A Go HTTP API for classified ads, backed by PostgreSQL. It reads user nicknames from a separate user service.

The assignment is in [INSTRUCTIONS.md](INSTRUCTIONS.md). This page explains what was done for each task and why. Each task is one commit, prefixed `task-X:`, so the history can be read task by task.

## Run it

Requirements: Go 1.26 or later, and Docker with the Compose plugin.

```bash
docker compose up -d       # PostgreSQL (schema and seed data), the ads API on :8080, the user service on :8081
go test ./...              # unit tests
```

```bash
curl -s http://localhost:8080/v2/ads/1
curl -s -X POST http://localhost:8080/v2/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Mountain bike","price":120.00,"photo_url":"https://example.com/photos/bike.jpg"}'
```

The schema is only applied to a new database. After pulling a new migration, recreate it with `docker compose down -v`, which deletes its data.

## What was done

### 1. Fix `GetAdByID`
The usecase asked the database for ad `0` instead of the requested ID, so it never returned the right ad. It now uses the requested ID. The tests now expect the exact ID, where before they accepted any value, which is how the bug went unnoticed. A mock test that was already failing was fixed too.

### 2. Delete an ad
`DELETE /v2/ads/{id}`, with the endpoint, usecase and DAO method. Only the user who published the ad can delete it:

| Status | When |
|--------|------|
| `204`  | deleted |
| `400`  | invalid ID |
| `401`  | not authenticated |
| `403`  | not the owner |
| `404`  | unknown ad |

### 3. Username in `GetAdByID`
The ad now comes with `"username"`, read from the user service through the provided client.

- **The ad is still returned if the user service fails.** The nickname is extra information, so an outage of another service must not break ad pages. When the user service is down, slower than 500 ms or doesn't know the user, the answer has `"username": null` and the failure is logged.
- **Nicknames are cached in memory**, because ad reads are under heavy load and nicknames rarely change. The cache keeps 1,000 users for 5 minutes and drops the least recently read first. Simultaneous reads of the same missing user share one call. A failed call is remembered for 5 seconds, so a user service that is down isn't called on every read.
- The cache only depends on the `UserClient` interface. If more services needed user data, it could be replaced by a local copy of the users kept up to date by events, without changing the usecase.

### 4. `price_cents` becomes a decimal `price`
Renaming the field in place would break every mobile app already released. So the change comes with a **v2 API**:

| Version       | Routes    | Price                           | Filters                              |
|---------------|-----------|---------------------------------|--------------------------------------|
| v2            | `/v2/ads` | `"price": 19.99`, in euros      | `min_price`, `max_price`             |
| v1 deprecated | `/ads`    | `"price_cents": 1999`, in cents | `min_price_cents`, `max_price_cents` |

- v1 keeps working unchanged, and can be removed once its traffic is gone.
- Both versions share the same handlers and business rules.
- Prices stay in **cents** everywhere except the HTTP layer. The conversion never goes through a float, so no cent is ever lost to rounding.
- An amount with more than 2 decimals is rejected with a `400`.

### 5. Bulk import creating duplicates
Ads were saved one by one, so a failure halfway left some of them created, and the retry created them again.

- **All or nothing:** an import now runs in a single transaction. After an error, nothing was created, so sending it again is safe.
- **Retries after a lost response:** an import can succeed while its response never reaches the client. For that case, the client can send an `Idempotency-Key` header, a unique value per import that it reuses when retrying:
  - same key, same ads: nothing is created, and the original response is returned;
  - same key, different ads: `422`, because it's a client bug.
- Two simultaneous retries with the same key create the ads only once: the database makes the second one wait for the first.

### 6. At most 5 ads per rolling 24 hours
`POST /ads` answers `429 Too Many Requests` once a user has created 5 ads in the last 24 hours. The `Retry-After` header gives the time until the next slot frees up. Bulk imports are not limited by this quota and not counted in it, as requested.

- **Parallel requests can't get past the limit:** a per-user lock in PostgreSQL serializes the creations of each user.
- Each creation is recorded in its own table, so the quota keeps working after ads are deleted. The `QUOTA_COUNT_DELETED_ADS` setting tells whether deleted ads still count:
  - `true` (default): they still count, so deleting ads doesn't let a user publish more;
  - `false`: deleting an ad frees its slot.
- If the lock can't be obtained within 2 seconds, the API answers `503` instead of letting requests pile up.

### Also fixed
- A missing or invalid `Authorization` header (not a UUID) now gives `401` instead of `500`.
- Docker Compose could start the API before the database was ready.
- All SQL queries were checked for injection: user values are always passed as parameters, never concatenated into the SQL.

## Tests

Every change comes with tests:

- **Unit tests** for each layer: HTTP handlers, usecases (with a mocked database), PostgreSQL queries, the user cache, configuration and the authentication middleware.
- **Integration tests** against a real PostgreSQL, for what mocks can't check. Examples: 20 identical imports sent in parallel create their ads once, and 30 parallel creations stop at 5. They run with:

```bash
docker compose up -d
TEST_DATABASE_URL='postgres://ads:ads@localhost:5432/ads?sslmode=disable' go test ./...
```

**Bonus, CI:** a GitHub Actions workflow runs on every pull request and every push to `main`. It checks formatting, runs `go vet`, checks that `go.mod` is tidy, then runs all tests, integration tests included, with the race detector.

## Reference

### Endpoints

| Method   | Path              | Auth | Description |
|----------|-------------------|------|-------------|
| `POST`   | `/v2/ads`         | yes  | Create an ad (5 per rolling 24 hours) |
| `GET`    | `/v2/ads/{id}`    | no   | Get an ad, with its owner's username |
| `DELETE` | `/v2/ads/{id}`    | yes  | Delete an ad (only its owner) |
| `GET`    | `/v2/ads`         | no   | List ads, filtered by `title`, `user_id`, `min_price`, `max_price` |
| `POST`   | `/v2/ads/import`  | yes  | Import several ads at once (optional `Idempotency-Key`) |

The same routes exist without `/v2` for v1. The full specification is in [openapi.yaml](ads/internal/cmd/ads-api/specs/openapi.yaml).

**Authentication:** send the user ID, a UUID, in the `Authorization` header, for example `Authorization: 00000000-0000-0000-0000-000000000001`.

### Configuration

| Variable                  | Default                 | Meaning |
|---------------------------|-------------------------|---------|
| `HTTP_ADDR`               | `:8080`                 | Address the API listens on |
| `DATABASE_URL`            | local PostgreSQL        | PostgreSQL connection string |
| `IDENTITY_URL`            | `http://localhost:8081` | User service |
| `IDENTITY_TIMEOUT`        | `500ms`                 | Maximum wait for the user service |
| `USER_CACHE_SIZE`         | `1000`                  | Users kept in memory |
| `USER_CACHE_TTL`          | `5m`                    | How long a nickname is kept, so a renamed user shows up at most this late |
| `QUOTA_COUNT_DELETED_ADS` | `true`                  | Whether deleted ads count in the quota |

## Known limits and next steps

These are outside the tasks, but would be worth doing before a real release:

- **Listing ads** has no pagination and no index on the filtered columns. It returns every matching ad.
- **Title search** treats `%` and `_` typed by users as wildcards, because it uses PostgreSQL's `ILIKE`: searching `a_b` also finds `a.b`. They should be escaped before the query. It's an easy trap to miss: I reported it in Prisma, where an `insensitive` match had the same flaw and showed me another account's data ([prisma/orm#22072](https://github.com/prisma/orm/issues/22072)).
- **Idempotency keys** are never deleted. They should expire after a while, for example 24 hours.
- **Migrations** are applied by the PostgreSQL image on a new database only. A migration tool would apply them to existing databases and track which ones ran.
- **Docker Compose** is for local use only: PostgreSQL is reachable from outside with a default password.
