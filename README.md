# Peduli Covid

REST API for booking COVID-19 isolation beds in Indonesian hospitals. Users search
provinces → cities → hospitals → bed types, reserve a bed, receive an invoice, pay it,
and a hospital admin verifies the reservation. Reference bed-availability data is
mirrored from the public [rs-bed-covid-api](https://rs-bed-covid-api.vercel.app).

Built in Go with Clean Architecture: `controllers` (HTTP) → `businesses` (use cases +
domain interfaces) → `drivers` (PostgreSQL and third-party HTTP). Dependencies point
inward only, so business logic has no knowledge of Echo or GORM.

## Stack

| Concern     | Choice                                     |
| ----------- | ------------------------------------------ |
| Language    | Go 1.16                                    |
| HTTP        | [Echo v4](https://echo.labstack.com)       |
| ORM         | [GORM](https://gorm.io) + PostgreSQL       |
| Auth        | JWT (HS256) via `golang-jwt/jwt`           |
| Config      | [Viper](https://github.com/spf13/viper)    |
| Test / Mock | testify + mockery                          |
| API spec    | OpenAPI 3.0 (`swagger/swagger.yaml`)       |

## Quick start

```bash
# 1. Prepare the database
createdb peduli_covid
psql -d peduli_covid -f files/db.sql

# 2. Create your local config (gitignored — never commit it)
cp app/config/example-config.json app/config/config.json
$EDITOR app/config/config.json    # fill in database credentials + a strong jwt.secret

# 3. Run
go run app/main.go
```

Server listens on `server.address` from the config (default `:9090`). GORM
auto-migrates every table on boot, so `files/db.sql` is only needed for the seed rows
and triggers.

## Configuration

`app/config/config.json` is **gitignored**. `app/config/example-config.json` is the
committed template and contains only `CHANGE_ME` placeholders.

Every key can be overridden by an environment variable — dots become underscores,
so `jwt.secret` → `JWT_SECRET` and `database.pass` → `DATABASE_PASS`. Use env vars for
secrets in any deployed environment:

```bash
export JWT_SECRET='...'
export DATABASE_PASS='...'
go run app/main.go
```

| Key                | Env var           | Meaning                                  |
| ------------------ | ----------------- | ---------------------------------------- |
| `server.address`   | `SERVER_ADDRESS`  | Listen address, e.g. `:9090`             |
| `context.timeout`  | `CONTEXT_TIMEOUT` | Use-case context timeout in seconds      |
| `database.host`    | `DATABASE_HOST`   | PostgreSQL host                          |
| `database.port`    | `DATABASE_PORT`   | PostgreSQL port (`5432`)                 |
| `database.user`    | `DATABASE_USER`   | PostgreSQL user                          |
| `database.pass`    | `DATABASE_PASS`   | PostgreSQL password                      |
| `database.name`    | `DATABASE_NAME`   | Database name                            |
| `jwt.secret`       | `JWT_SECRET`      | HMAC signing key — keep this secret      |
| `jwt.expired`      | `JWT_EXPIRED`     | Token lifetime in hours                  |

The config file is looked up in `./app/config`, `../app/config`, `.`, and
`$APP_PATH/app/config` if `APP_PATH` is set.

## Project layout

```
app/           entrypoint, config loading, JWT middleware, route table
businesses/    use cases + Domain/Repository/Usecase interfaces (one pkg per entity)
controllers/   Echo handlers with request/ and response/ DTOs
drivers/       postgres/ repositories, thirdparties/ HTTP clients, domain_factory.go
helpers/       bcrypt, error messages, constants, random strings
files/db.sql   schema, triggers, seed rows
swagger/       OpenAPI 3.0 specification
codewiki/      code wiki — architecture, API reference, data model, flows
```

## API at a glance

Public: `POST /users/register`, `POST /users/login`, `POST /admins/register`,
`POST /admins/login`. Everything else requires `Authorization: Bearer <token>`, and
several routes additionally require the `user` or `admin` role.

Full endpoint table with payloads: **[codewiki/api.md](codewiki/api.md)**.

## Testing

```bash
go test ./...                                   # all use-case tests
go test -cover ./businesses/...                 # with coverage
```

Use cases are tested against mockery-generated mocks in each `businesses/*/mocks`
package. Regenerate them with:

```bash
mockery --name=Repository --dir=businesses/<entity> --output=businesses/<entity>/mocks
```

## Code wiki

| Page                                          | Contents                                           |
| --------------------------------------------- | -------------------------------------------------- |
| [Architecture](codewiki/architecture.md)      | Layers, dependency rule, wiring, request lifecycle |
| [API reference](codewiki/api.md)              | Every route, payload, auth requirement             |
| [Data model](codewiki/data-model.md)          | Tables, relationships, domain structs              |
| [Business flows](codewiki/business-flows.md)  | Reservation, payment, verification, data cloning   |
| [Development guide](codewiki/development.md)  | Setup, adding an entity, testing, conventions      |
| [Security notes](codewiki/security.md)        | Auth model, secret handling, known gaps            |

## Security

Never commit `app/config/config.json`. Passwords are stored as bcrypt hashes and are
not returned by any endpoint. Known remaining gaps are tracked in
[codewiki/security.md](codewiki/security.md).
