# API Reference

Base URL: `http://<host><server.address>` (default `http://localhost:9090`).
The machine-readable spec lives in [`swagger/swagger.yaml`](../swagger/swagger.yaml);
this page is the authoritative description of what the code actually registers in
[`app/routes/routes.go`](../app/routes/routes.go).

## Response envelope

Success:

```json
{ "data": { "…": "…" }, "message": "Success", "messages": null }
```

Error:

```json
{ "data": null, "message": "Something not right", "messages": ["invalid amount"] }
```

## Authentication

`POST /users/login` and `POST /admins/login` return an HS256 JWT:

```json
{ "data": { "token": "eyJhbGci…" }, "message": "Success", "messages": null }
```

Send it on every other route:

```
Authorization: Bearer eyJhbGci…
```

The token carries only `{ "id": <user id>, "exp": … }`. The role is **not** in the
token — role-guarded routes resolve it from the database on each request via
`RoleValidation`. A token expires after `jwt.expired` hours.

Auth column legend: **—** public · **JWT** any valid token · **user** / **admin** JWT
plus that role.

## Accounts

| Method | Path               | Auth | Body                                                       |
| ------ | ------------------ | ---- | ---------------------------------------------------------- |
| POST   | `/users/register`  | —    | `{email, password, phone, role_id}`                        |
| POST   | `/users/login`     | —    | `{email, password}` → `{token}`                            |
| POST   | `/admins/register` | —    | `{email, password, phone, role_id, hospital_id}`           |
| POST   | `/admins/login`    | —    | `{email, password}` → `{token}`                            |

Both register endpoints write to the same `users` table; `hospital_id` is what makes a
row an admin of a specific hospital. Both return the string `"Successfully inserted"` in
`data` rather than the created account.

`role_id` is taken straight from the request body — see
[security.md](security.md#1-role_id-is-client-supplied-at-registration).

## Live upstream data (`/rsbedcovid`)

Proxies the external COVID bed API without touching PostgreSQL. All routes are `GET`
and require **JWT**.

| Path                      | Query params                        | Returns                                    |
| ------------------------- | ----------------------------------- | ------------------------------------------ |
| `/rsbedcovid/province`    | —                                   | `[{id, name}]`                             |
| `/rsbedcovid/city`        | `province_id`                       | `[{id, name}]`                             |
| `/rsbedcovid/hospital`    | `province_id`, `city_id`, `types`   | `[{id, name, address, phone, queue, bed_availability, info}]` |
| `/rsbedcovid/bed-detail`  | `hospital_id`, `types`              | `[{title, bed_available, bed_empty, queue}]` |
| `/rsbedcovid/location`    | `hospital_id`                       | `{id, name, address, lat, long, gmaps}`    |

`types` selects the bed category upstream (COVID vs. non-COVID).

## Cloning upstream data into PostgreSQL (`/clone`)

Each `POST` fetches from the upstream API and upserts into the local tables. Run them
in this order — every step depends on the previous one's rows.

| Order | Method | Path              | Auth | Effect                                              |
| ----- | ------ | ----------------- | ---- | --------------------------------------------------- |
| 1     | POST   | `/clone/province` | JWT  | Fills `provinces`                                    |
| 2     | POST   | `/clone/city`     | JWT  | Fills `cities` for every stored province             |
| 3     | POST   | `/clone/hospital` | JWT  | Fills `hospitals` for every stored city              |
| 4     | POST   | `/clone/bedtype`  | JWT  | Fills `bedtypes` for every stored hospital           |

These are heavy fan-out calls against a third-party API — treat them as admin
maintenance operations, not per-request work.

## Cached catalogue

| Method | Path         | Auth | Query           | Returns                    |
| ------ | ------------ | ---- | --------------- | -------------------------- |
| GET    | `/province/` | JWT  | —               | all provinces              |
| GET    | `/city/`     | JWT  | `province_code` | cities in that province    |
| GET    | `/hospital/` | JWT  | `city_id`       | hospitals in that city     |
| GET    | `/bedtype/`  | JWT  | `hospital_id`   | bed types at that hospital |

Note the trailing slash — these are registered as `GET "/"` inside their group.

## Reservations

| Method | Path                     | Auth  | Notes                                                     |
| ------ | ------------------------ | ----- | --------------------------------------------------------- |
| POST   | `/reservation/`          | user  | Body `{hospital_id, bedtype_id}`. `user_id` is taken from the JWT, not the body. Returns the created **invoice**. |
| GET    | `/reservation/user`      | user  | Reservations belonging to the caller                      |
| GET    | `/reservation/admin`     | admin | Reservations at the caller's `hospital_id`                |
| PUT    | `/reservation/id/:id`    | admin | Verifies the reservation — see below                      |

`PUT /reservation/id/:id` maps to `UpdateStatusDone`. It rejects the request unless the
reservation is already `paid`, then sets it to `done`, decrements `bed_empty`, and
notifies the patient. It responds with the string `"Data Updated"` in `data`.

## Invoices

| Method | Path                | Auth | Notes                                |
| ------ | ------------------- | ---- | ------------------------------------ |
| GET    | `/invoice/user`     | user | Invoices for the caller              |
| GET    | `/invoice/id/:id`   | user | A single invoice by id               |

## Payments

| Method | Path              | Auth | Notes                                                 |
| ------ | ----------------- | ---- | ----------------------------------------------------- |
| POST   | `/payment/`       | user | Body `{paymentmethod_id, reservation_id, amount}`     |
| GET    | `/payment/user`   | user | Payments made by the caller                           |

`amount` must equal `RESERVATION_FEE + ADMIN_FEE` = **151000** exactly, or the request
fails with `invalid amount`. `date` is stamped server-side as `YYYY-MM-DD`.

> Note the asymmetry: the invoice `total` is `RESERVATION_FEE + AMOUNT_CODE` (150123 —
> the unique-code convention common to Indonesian bank transfers), while payment
> validation expects `RESERVATION_FEE + ADMIN_FEE` (151000). See
> [security.md](security.md#known-gaps).

## Notifications

| Method | Path                  | Auth | Notes                                              |
| ------ | --------------------- | ---- | -------------------------------------------------- |
| GET    | `/notification/user`  | JWT  | Notifications for the caller (user id from claims)  |

Notifications are written by the system, never by a client. Codes are `reservation`,
`payment`, and `verified` — see [business flows](business-flows.md).

## Status codes

| Code | When                                                                 |
| ---- | -------------------------------------------------------------------- |
| 200  | Success — including creates, this API does not return 201            |
| 400  | Request body failed to bind                                          |
| 403  | Missing/invalid/expired JWT, or the role guard rejected the caller    |
| 500  | Any use-case or repository error, including business-rule violations |

Business-rule failures such as `no available bed`, `invalid amount`, and `status unpaid`
surface as **500**, not 400/409.
