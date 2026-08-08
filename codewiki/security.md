# Security Notes

## Secret handling

`app/config/config.json` holds the database password and the JWT signing key. It is
**gitignored and has never been committed** — `git log --all -- app/config/config.json`
returns nothing. Only `example-config.json` is tracked, and it contains `CHANGE_ME`
placeholders.

In any deployed environment prefer environment variables over the file. Viper is
configured with `AutomaticEnv` and a `.` → `_` key replacer, so:

```bash
export JWT_SECRET='<32+ random bytes, base64>'
export DATABASE_PASS='…'
```

overrides `jwt.secret` and `database.pass` without those values ever touching disk.

If a secret is ever committed, **rotate it**. Deleting the file in a later commit does not
remove it from history, and a JWT signing key that leaks lets anyone mint a valid token
for any user id.

## Authentication and authorization

- Passwords are bcrypt hashes (`helpers/encrypt/bcrypt.go`), stored via
  `GenerateFromPassword` at `bcrypt.DefaultCost` and checked with
  `CompareHashAndPassword`. Cost is embedded in each hash, so hashes written under the
  previous lower cost still validate — they are simply weaker until the user next sets a
  password.
- Tokens are HS256 JWTs carrying `{id, exp}` only, signed with `jwt.secret` and expiring
  after `jwt.expired` hours.
- Roles are **not** in the token. `RoleValidation` in `app/routes/routes.go` re-reads the
  role from the database on every guarded request, so a role change takes effect
  immediately rather than at the next login.
- Ownership is enforced by deriving `user_id` from `middleware.GetUser(c).ID` rather than
  from the request body, even where the DTO carries a `user_id` field.
- Password hashes are not exposed: `controllers/users/response` and
  `controllers/admins/response` omit the field entirely.

## Known gaps

These are open. They are listed in rough order of severity.

### 1. `role_id` is client-supplied at registration
`POST /users/register` and `POST /admins/register` both take `role_id` straight from the
request body, and `/admins/register` also takes `hospital_id`. Anyone can register
themselves as an `admin` of any hospital and immediately reach the admin-only reservation
routes. Registration should assign the patient role server-side, with admin provisioning
moved behind an authenticated admin-only endpoint.

### 2. No database transactions
None of the multi-step flows are wrapped in a transaction — see
[business-flows.md](business-flows.md#transaction-boundaries--none). A failure partway
through `reservations.Store` can consume a `bed_available` slot without producing an
invoice, and nothing reconciles it afterwards.

### 3. Invoice total and payment amount disagree
The invoice is created with `Total = RESERVATION_FEE + AMOUNT_CODE` (150123) while
`payments.Store` requires `Amount == RESERVATION_FEE + ADMIN_FEE` (151000). A client that
pays exactly what the invoice says is rejected. One of the two constants is wrong; the
fee model needs a decision before either is changed.

### 4. Business-rule failures return 500
`no available bed`, `invalid amount`, and `status unpaid` all surface as
`500 Internal Server Error` and expose the raw Go error string in `messages`. They should
be 4xx, and internal errors should not be echoed verbatim to clients.

### 5. No input validation
Nothing checks that `email` looks like an address, that `password` meets any minimum, or
that a duplicate email is rejected before the insert. Add validation at the request-DTO
boundary.

### 6. No rate limiting on login
`POST /users/login` and `/admins/login` accept unlimited attempts. Add throttling per IP
and per account.

### 7. `sslmode=disable` on the database connection
`drivers/postgres/driver.go` hardcodes `sslmode=disable` in the DSN. Acceptable for a
local database over loopback; unacceptable for a managed or remote instance. Make it
configurable and default to `require` in production.

### 8. Invoice codes use `math/rand`
`str.RandAlphanumericString` seeds `math/rand` with the current time. Codes are 8 digits
and predictable. They are used for human reference rather than authorization, so this is
low severity, but `crypto/rand` costs nothing here.

### 9. No token revocation
There is no denylist or refresh mechanism. A leaked token stays valid until `exp`. Keep
`jwt.expired` short.

### 10. Trailing-slash and dead-schema drift
Some routes are only reachable with a trailing slash, and `files/db.sql` still defines an
`admins` table and a `notifications.admin_id` column that no code touches. Neither is
exploitable; both are cleanup work tracked in
[data-model.md](data-model.md#schema-drift-to-be-aware-of).

## Reviewing a change

```bash
git diff --cached -- app/config/            # never stage config.json
grep -rn "password\|secret\|token" --include="*.go" <changed files>
```

Check that new response DTOs do not carry `Password`, that new handlers take the caller
id from JWT claims, and that new routes are inside a `JWTWithConfig` group unless they are
deliberately public.
