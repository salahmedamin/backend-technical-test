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

## Model

There are 2 entities in this sample:
- ad (title, price, etc...)
- user (id and nickname only)

## API

| Method | Path          | Auth | Description                                                                       |
|--------|---------------|------|-----------------------------------------------------------------------------------|
| `POST` | `/ads`        | yes | Create an ad                                                                      |
| `GET` | `/ads/{id}`   | no | Get a single ad                                                                   |
| `DELETE` | `/ads/{id}` | yes | Delete an ad (only by the user who published it)                               |
| `GET` | `/ads`        | no | List ads (filterable by `title`, `user_id`, `min_price_cents`, `max_price_cents`) |
| `POST` | `/ads/import` | yes | Bulk ad import                                                                    |

```bash
# Health check
curl -s -v http://localhost:8080/health

# List ads (with optional filters)
curl -s 'http://localhost:8080/ads?title=bike&min_price_cents=1000'

# Get a single ad
curl -s http://localhost:8080/ads/1

# Create an ad (requires Authorization header)
curl -s -X POST http://localhost:8080/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Mountain bike","price_cents":12000,"photo_url":"https://example.com/photos/bike.jpg"}'
```

### Username

`GET /ads/{id}` returns the nickname of the user who published the ad in `username`, read from the user service.

```json
{"id": 1, "title": "Leather sofa #1", "price_cents": 25000, "user_id": "00000000-0000-0000-0000-000000000002", "username": "bob", ...}
```

The nickname is extra information, so the ad is still returned when the user service fails, is slower than `IDENTITY_TIMEOUT` (500ms by default), or does not know the user: `username` is then `null`, and the failure is logged.

Ads are read far more often than nicknames change, so nicknames are kept in memory:

| Variable          | Default | Meaning                                                                       |
|-------------------|---------|-------------------------------------------------------------------------------|
| `USER_CACHE_SIZE` | `1000`  | Users kept. When it is full, the least recently read one is dropped.          |
| `USER_CACHE_TTL`  | `5m`    | How long a nickname is kept, so a renamed user shows up at most this late.    |

Simultaneous reads of a user that is not in memory share a single call to the user service. A failed call is remembered for 5 seconds, so that a user service that is down is not called again on every read.

The cache only knows the `UserClient` interface of `users/pkg`. If more services needed user data, or ads had to show nicknames during long outages of the user service, it could be replaced by a local copy of the users kept up to date by events from the user service, without changing the usecase.

## Authentication

To pass authentication information to a call, simply add the `Authorization` header with the user ID in plain text.

It will be extracted by the service.

```
Authorization: 00000000-0000-0000-0000-000000000001
```

## Tests

To launch all the tests:

```shell
go test ./...
```
