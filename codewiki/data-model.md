# Data Model

Two representations of every entity:

- **`businesses/<entity>/domain.go` → `Domain`** — the layer-independent struct with
  JSON tags. This is what use cases and controllers pass around.
- **`drivers/postgres/<entity>/record.go`** — the GORM model, plus unexported
  `toDomain()` / `fromDomain()` converters. Never leaves the driver layer.

Every table carries `created_at`, `updated_at`, and `deleted_at`. `deleted_at` is GORM's
soft delete (`gorm.DeletedAt`), so ordinary queries exclude deleted rows automatically.
`updated_at` is maintained by the `update_modified_column()` trigger installed on every
table in `files/db.sql`.

## Relationships

```
roles ──< users ──< reservations >── hospitals ──< bedtypes
                        │                 │
                        │            cities ──< (province_code) provinces
                        ├──< invoices
                        └──< payments >── paymentmethods
        users ──< notifications
```

Read `A ──< B` as "one A has many B".

`users` doubles as the admin table: a row with a `hospital_id` and the `admin` role is a
hospital administrator. `businesses/admins` reuses `users.Domain` and `users.Repository`
entirely; it exists only to expose a separate register/login surface.

## Tables

### `roles`
| Column | Type | Notes |
| ------ | ---- | ----- |
| `id`   | serial PK | |
| `code` | text | matched against `consts.ADMIN_ROLE` / `consts.USER_ROLE` |
| `name` | text | display name |

`code` is the value the `RoleValidation` middleware compares against — the literals are
`"admin"` and `"user"` in `helpers/const/const.go`.

### `users`
| Column | Type | Notes |
| ------ | ---- | ----- |
| `id` | serial PK | |
| `role_id` | FK → `roles` | |
| `hospital_id` | int | `0` for patients; the hospital an admin belongs to |
| `email` | text | login identifier |
| `password` | text | **bcrypt hash** — never returned by any endpoint |
| `phone` | text | |

### `provinces` / `cities`
| Table | Columns | Notes |
| ----- | ------- | ----- |
| `provinces` | `id`, `code` (UNIQUE), `name` | `code` mirrors the upstream API's province id |
| `cities` | `id`, `province_code` (FK → `provinces.code`), `code`, `name` | linked by **code**, not by id |

The GORM model for cities uses `ProvinceCode`, so the `province_id` column created in
the original `create table` is vestigial — `province_code` (added by the `ALTER` at the
bottom of `db.sql`) is the live link.

### `hospitals`
`id`, `city_id` (FK), `name`, `address`, `phone`, `total_bed_available`.
`total_bed_available` is present in the schema but not carried on `hospitals.Domain`;
live counts are tracked per bed type instead.

### `bedtypes`
| Column | Type | Notes |
| ------ | ---- | ----- |
| `id` | serial PK | |
| `hospital_id` | FK → `hospitals` | |
| `name` | text | e.g. the upstream bed category title |
| `bed_available` | int | decremented when a reservation is **created** |
| `bed_empty` | int | decremented when a reservation is **verified** |

The two counters are the crux of the domain: `bed_available` is the bookable pool
(reduced on booking so two patients cannot claim the same bed), `bed_empty` is the
physically unoccupied count (reduced only once an admin confirms the patient arrived).

### `reservations`
`id`, `user_id` (FK), `hospital_id` (FK), `bedtype_id` (FK), `status`.

`status` moves through `pending` → `paid` → `done`, using the `consts.STATUS_*` values.

### `invoices`
| Column | Type | Notes |
| ------ | ---- | ----- |
| `id` | serial PK | |
| `reservation_id` | FK → `reservations` | one invoice per reservation |
| `code` | text | `"INV" + 8 random digits` |
| `total` | numeric(20,3) | `RESERVATION_FEE + AMOUNT_CODE` = 150123 |
| `admin_fee` | numeric(20,3) | populated from `consts.ADMIN_FEE` = 1000 |

### `payments`
`id`, `paymentmethod_id` (FK), `reservation_id` (FK), `amount`, `date`.
`amount` is validated against `RESERVATION_FEE + ADMIN_FEE` = 151000; `date` is stamped
server-side as `YYYY-MM-DD`.

### `paymentmethods`
`id`, `code`, `name`. Reference data — seed it yourself, no clone endpoint fills it.

### `notifications`
`id`, `user_id` (FK), `code`, `details`. `code` is one of `reservation`, `payment`,
`verified`. `details` is a pre-rendered Indonesian sentence written by the use case.

The `admin_id` column exists in `db.sql` but is absent from the GORM model — admins
receive notifications as ordinary `users` rows addressed by `user_id`.

## Schema drift to be aware of

`files/db.sql` is the original hand-written schema; `dbMigrate()` in `app/main.go` runs
GORM `AutoMigrate` on every boot and is the effective source of truth. Where they
disagree, AutoMigrate wins:

| Item | Status |
| ---- | ------ |
| `admins` table | Dead. Admin accounts live in `users`; nothing reads or writes it. |
| `notifications.admin_id` | Dead — not on the GORM model. |
| `cities.province_id` | Dead — superseded by `province_code`. |
| `hospitals.total_bed_available` | Not on the domain struct; never updated. |

## Third-party shapes

`businesses/rsbedcovid/domain.go` holds read-only structs for the upstream API
(`ProvinceDomain`, `CityDomain`, `HospitalDomain`, `BedDetailDomain`,
`HospitalLocationDomain`). Their ids are **strings**, matching the upstream payload; the
clone use cases translate them into local integer-keyed rows.
