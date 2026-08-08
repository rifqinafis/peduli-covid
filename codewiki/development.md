# Development Guide

## Setup

```bash
go mod download

createdb peduli_covid
psql -d peduli_covid -f files/db.sql

cp app/config/example-config.json app/config/config.json
$EDITOR app/config/config.json          # real credentials, gitignored

go run app/main.go
```

Run from the repository root — the config lookup path list starts with `./app/config`.
If you need to run from elsewhere, set `APP_PATH` to the repo root or override the
individual settings with env vars (`JWT_SECRET`, `DATABASE_PASS`, …).

## Testing

```bash
go test ./...
go test -cover ./businesses/...
go test -run TestStore ./businesses/reservations
```

Tests cover the business layer only. Each `businesses/<entity>/usecase_test.go` builds
the use case with mockery mocks from `businesses/<entity>/mocks`, so no database or
network is involved.

The shape they follow:

```go
func TestStore(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		bedtypeRepository.On("GetByID", mock.Anything, mock.AnythingOfType("int")).
			Return(bedtypeDomain, nil).Once()
		// … arrange the rest of the collaborators …

		result, err := usecase.Store(context.Background(), &domain)

		assert.Nil(t, err)
		assert.NotNil(t, result)
	})
}
```

Use `.Once()` on every expectation so a call-count regression fails loudly, and drive
error branches by returning an error from the specific mock that should fail.

Untested today: `controllers/`, `drivers/postgres/`, `drivers/thirdparties/`,
`businesses/users`, `businesses/admins`, and `businesses/rsbedcovid`.

## Regenerating mocks

Mocks are checked in and generated with [mockery](https://github.com/vektra/mockery)
2.7.4:

```bash
mockery --name=Repository --dir=businesses/<entity> --output=businesses/<entity>/mocks
mockery --name=Usecase    --dir=businesses/<entity> --output=businesses/<entity>/mocks
```

Files are named after the interface (`Repository.go`, `Usecase.go`). Regenerate whenever
you change an interface in `domain.go` — a stale mock still compiles and silently stops
matching the real contract.

## Adding an entity

Follow the existing packages exactly; every entity has the same seven files.

1. **`businesses/<entity>/domain.go`** — the `Domain` struct plus `Usecase` and
   `Repository` interfaces. Declare only the repository methods the use case actually
   needs.
2. **`businesses/<entity>/usecase.go`** — an unexported struct holding its repositories
   and `contextTimeout`, a `NewXUsecase(...) Usecase` constructor, and methods that each
   open `ctx, cancel := context.WithTimeout(ctx, uc.contextTimeout); defer cancel()`.
3. **`drivers/postgres/<entity>/record.go`** — the GORM model and unexported
   `toDomain()` / `fromDomain()` converters.
4. **`drivers/postgres/<entity>/postgres.go`** — `NewPostgresRepository(db)` returning
   the business-layer `Repository` interface, plus the queries.
5. **`drivers/domain_factory.go`** — add `NewXRepository(db *gorm.DB) xDomain.Repository`.
6. **`controllers/<entity>/`** — `http.go` handlers plus `request/json.go` (`ToDomain()`)
   and `response/json.go` (`FromDomain()`).
7. **`app/main.go`** — wire repo → usecase → controller, add the controller to
   `ControllerList`, add the model to `dbMigrate`, and register routes in
   `app/routes/routes.go`.

Then generate mocks and write `usecase_test.go`.

## Conventions

- **Import aliases in `main.go`** use a leading underscore (`_userUsecase`) to keep the
  three same-named packages per entity apart. Nowhere else needs this.
- **Nothing from `drivers/` or `controllers/` may be imported by `businesses/`.** If a
  use case needs another entity's data, it takes that entity's `Repository` interface —
  never its `Usecase`.
- **Errors** shared across use cases belong in `helpers/messages/message.go`. Keep
  one-off, entity-specific messages inline.
- **Magic numbers and status strings** belong in `helpers/const/const.go`.
- **Handlers** always return `controller.NewSuccessResponse` or
  `controller.NewErrorResponse` so the envelope stays uniform.
- **The caller's identity** comes from `middleware.GetUser(c).ID`, never from the request
  body, even when the DTO has a `user_id` field.
- **`gofmt`** everything: `gofmt -l .` must print nothing.

## Before you push

```bash
gofmt -l .          # must be empty
go vet ./...
go build ./...
go test ./...
```

Never commit `app/config/config.json`. If a secret does get committed, rotating it is
mandatory — removing the file from the working tree does not remove it from history.
