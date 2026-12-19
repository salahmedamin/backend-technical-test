# Way of working

This repository is read-only, click on "Use this template" => "Create a new repository" and work on your copy just as you would on a live one. \
Please make sure the first commit on your repo is the fresh copy of the original repository, please start your work from the second commit only. \
Once you are satisfied with your work, please send your public repository url to the hiring manager.

# Hiring instructions

Please refer to [these instructions](INSTRUCTIONS.md).

# Ads API

A small Go HTTP API around a single domain: *ads* (classified ads).

The API needs an up-and-running postgres database, which can be launched via the provided Docker Compose file.

## Requirements

- Go 1.26 or later
- Docker with the Compose plugin

## Launching the stack

```bash
docker compose up -d
```

This starts PostgreSQL with the schema and seed data already applied, the `ads` api, and the `users` api it reads nicknames from.

The schema is only applied to a new database. After pulling a new migration, recreate it (this deletes its data) with `docker compose down -v`.

## Model

There are 2 entities in this sample:
- ad (title, price, etc...)
- user (id and nickname only)

## API

| Method   | Path              | Auth | Description                                                           |
|----------|-------------------|------|-----------------------------------------------------------------------|
| `POST`   | `/v2/ads`         | yes  | Create an ad                                                          |
| `GET`    | `/v2/ads/{id}`    | no   | Get a single ad                                                       |
| `DELETE` | `/v2/ads/{id}`    | yes  | Delete an ad (only by the user who published it)                      |
| `GET`    | `/v2/ads`         | no   | List ads (filterable by `title`, `user_id`, `min_price`, `max_price`) |
| `POST`   | `/v2/ads/import`  | yes  | Bulk ad import                                                        |

### Versions

| Version       | Routes    | Price                           | Filters                              |
|---------------|-----------|---------------------------------|--------------------------------------|
| v2            | `/v2/ads` | `"price": 19.99`, in euros      | `min_price`, `max_price`             |
| v1 deprecated | `/ads`    | `"price_cents": 1999`, in cents | `min_price_cents`, `max_price_cents` |

Stakeholders asked for `price_cents` to become a decimal `price`. Renaming it in place would have broken every released mobile app, so the rename comes with a new version, and v1 can be removed once its traffic is gone.

Both versions offer the same features and share the same business rules. Only the HTTP layer knows about euros: prices are stored and handled in cents, and converted without going through a float, so no cent is ever lost. An amount with more than two decimals is rejected with a 400.

```bash
# Health check
curl -s -v http://localhost:8080/health

# List ads (with optional filters)
curl -s 'http://localhost:8080/v2/ads?title=bike&min_price=10'

# Get a single ad
curl -s http://localhost:8080/v2/ads/1

# Create an ad (requires Authorization header)
curl -s -X POST http://localhost:8080/v2/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Mountain bike","price":120.00,"photo_url":"https://example.com/photos/bike.jpg"}'
```

### Username

`GET /v2/ads/{id}` and `GET /ads/{id}` return the nickname of the user who published the ad in `username`, read from the user service.

```json
{"id": 1, "title": "Leather sofa #1", "price": 250.00, "user_id": "00000000-0000-0000-0000-000000000002", "username": "bob", ...}
```

The nickname is extra information, so the ad is still returned when the user service fails, is slower than `IDENTITY_TIMEOUT` (500ms by default), or does not know the user: `username` is then `null`, and the failure is logged.

Ads are read far more often than nicknames change, so nicknames are kept in memory:

| Variable          | Default | Meaning                                                                       |
|-------------------|---------|-------------------------------------------------------------------------------|
| `USER_CACHE_SIZE` | `1000`  | Users kept. When it is full, the least recently read one is dropped.          |
| `USER_CACHE_TTL`  | `5m`    | How long a nickname is kept, so a renamed user shows up at most this late.    |

Simultaneous reads of a user that is not in memory share a single call to the user service. A failed call is remembered for 5 seconds, so that a user service that is down is not called again on every read.

The cache only knows the `UserClient` interface of `users/pkg`. If more services needed user data, or ads had to show nicknames during long outages of the user service, it could be replaced by a local copy of the users kept up to date by events from the user service, without changing the usecase.

### Publication quota

A user can create at most 5 ads per rolling 24 hours, v1 and v2 combined. Beyond that, the API answers `429 Too Many Requests` with a `Retry-After` header. Bulk imports are neither limited by this quota nor counted in it.

`QUOTA_COUNT_DELETED_ADS` tells whether deleted ads count:

| Value            | Behavior                                                                                              |
|------------------|-------------------------------------------------------------------------------------------------------|
| `true` (default) | Every ad created in the last 24 hours counts, even if it was deleted since.                           |
| `false`          | Only ads that still exist count: deleting one allows another one to be published in its place.        |

Both modes rely on the same data, so the value can be changed at any time with a restart. Ads created before this feature was released do not count.

### Bulk import

An import creates all of its ads, or none of them: after an error, it can safely be sent again.

A client may also never receive the response of an import that succeeded. To make retries safe in that case too, send a unique `Idempotency-Key` header with each import, and the same one when retrying: the ads are not created again, and the original response is returned. Without this header, sending an import twice creates its ads twice.

```bash
curl -s -X POST http://localhost:8080/v2/ads/import \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Idempotency-Key: 6f1d2c1e-8f0e-4a52-9a57-0d8f3f8f7c11' \
  -H 'Content-Type: application/json' \
  -d '{"ads":[{"title":"Mountain bike","price":120.00,"photo_url":"https://example.com/photos/bike.jpg"}]}'
```

## Authentication

To pass authentication information to a call, simply add the `Authorization` header with the user ID in plain text.

It will be extracted by the service. A missing header, or a value that is not a UUID, is answered with a `401 Unauthorized`.

```
Authorization: 00000000-0000-0000-0000-000000000001
```

## Tests

To launch all the tests:

```shell
go test ./...
```

Some tests check how parallel requests behave on a real database. They are skipped by default, and run against the Docker Compose one with:

```shell
TEST_DATABASE_URL='postgres://ads:ads@localhost:5432/ads?sslmode=disable' go test ./...
```
