# Architecture

## The dependency rule

Four layers, dependencies pointing inward only:

```
                 ┌──────────────────────────────────────────┐
  HTTP request → │ controllers/<entity>/http.go             │  Echo handlers
                 │   request/json.go  → ToDomain()          │  DTO in
                 │   response/json.go ← FromDomain()        │  DTO out
                 └───────────────────┬──────────────────────┘
                                     │ calls Usecase interface
                 ┌───────────────────▼──────────────────────┐
                 │ businesses/<entity>/                     │
                 │   domain.go  — Domain struct,            │  the core
                 │                Usecase + Repository ifaces│
                 │   usecase.go — orchestration, rules      │
                 └───────────────────┬──────────────────────┘
                                     │ calls Repository interface
                 ┌───────────────────▼──────────────────────┐
                 │ drivers/postgres/<entity>/               │
                 │   record.go   — GORM model + converters  │  I/O
                 │   postgres.go — query implementation     │
                 │ drivers/thirdparties/rsbedcovid/         │
                 └──────────────────────────────────────────┘
```

The important consequence: **`businesses/` imports nothing from `controllers/` or
`drivers/`.** It declares the `Repository` interface it needs; `drivers/` implements it.
That is what makes every use case testable against a mock with no database.

`drivers/domain_factory.go` is the only place that knows both sides — it constructs
concrete repositories and returns them typed as the business-layer interface:

```go
func NewUserRepository(db *gorm.DB) userDomain.Repository {
	return userDB.NewPostgresRepository(db)
}
```

## Wiring (`app/main.go`)

`main` is a manual dependency-injection root. It runs in a fixed order:

1. `_config.GetConfig()` — Viper reads `config.json` plus env overrides.
2. `_dbDriver.ConfigDB{...}.InitialDB()` — opens the GORM PostgreSQL connection.
3. `dbMigrate(db)` — `AutoMigrate` for all ten entity models.
4. `_middleware.ConfigJWT{...}` — signing key and expiry from config.
5. Per entity: `repo := factory.NewXRepository(db)` → `uc := NewXUsecase(repo, …, timeout)`
   → `ctrl := NewXController(uc)`.
6. `routes.ControllerList{…}.RouteRegister(e)` — registers routes and middleware.
7. `e.Start(server.address)`.

Repositories are shared across use cases where a use case needs another entity's data.
`reservationUsecase`, for example, receives the invoice, user, hospital, bedtype, and
notification repositories — not their use cases — which keeps the call graph one level
deep and avoids use-case cycles.

## Request lifecycle

Take `POST /reservation`:

1. Echo matches the route in `app/routes/routes.go`.
2. `midware.JWTWithConfig` validates the bearer token into `JwtCustomClaims{ID}`.
3. `RoleValidation(consts.USER_ROLE, …)` reads the claims, looks the role up through
   `UserController.UserRole(claims.ID)`, and returns `403` unless it matches.
4. `ReservationController.Store` binds the body into `request.Reservations`, calls
   `ToDomain()`, and pulls the caller's ID from the JWT claims rather than the body.
5. `reservationUsecase.Store` applies a `context.WithTimeout(ctx, contextTimeout)` and
   runs the business rules.
6. Repositories translate `Domain` ↔ `record.go` GORM structs and hit PostgreSQL.
7. `controller.NewSuccessResponse` wraps the result in the envelope below.

## Response envelope

Every handler returns `controllers/base_response.go`:

```json
{ "data": { }, "message": "Success", "messages": null }
```

On error, `message` is `"Something not right"` and `messages` carries the error strings.
HTTP status is carried by the response code, not the body.

## Cross-cutting pieces

| File                          | Responsibility                                              |
| ----------------------------- | ----------------------------------------------------------- |
| `app/middleware/auth.go`      | `ConfigJWT.Init()` builds Echo's JWT config; `GenerateToken` mints HS256 tokens; `GetUser(c)` extracts claims |
| `app/routes/routes.go`        | Route table and the `RoleValidation` middleware factory      |
| `helpers/encrypt/bcrypt.go`   | `Hash` / `ValidateHash` around bcrypt                        |
| `helpers/messages/message.go` | Shared `error` values so use cases don't invent strings      |
| `helpers/const/const.go`      | Role codes, statuses, notification codes, fee amounts        |
| `helpers/str/str.go`          | Random numeric suffix for invoice codes                      |

## Timeouts

`context.timeout` (seconds) is loaded once and passed to every use-case constructor.
Each use-case method opens `context.WithTimeout` at the top and `defer cancel()`, so a
slow query or a slow third-party call cannot pin a request open indefinitely.
