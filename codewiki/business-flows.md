# Business Flows

Every rule below lives in `businesses/*/usecase.go`. Controllers and repositories carry
no business logic.

## 1. Registration and login

`businesses/users/usecase.go` and `businesses/admins/usecase.go` are near-identical:

**Store** — hash the password with `encrypt.Hash` (bcrypt), then persist. The plaintext
never reaches the repository.

**Login** — look the account up by email, `encrypt.ValidateHash(password, stored)`, then
`jwtAuth.GenerateToken(domain.ID)`. The token holds only the user id; the role is
resolved per request from the database.

The empty-credential guard uses `&&`:

```go
if strings.TrimSpace(Email) == "" && strings.TrimSpace(password) == "" {
	return "", messages.ErrEmailPasswordNotFound
}
```

so a request with only one field blank falls through to the lookup and fails there
instead — same outcome, different error message.

## 2. Cloning upstream reference data

`StoreFromAPI` exists on the province, city, hospital, and bedtype use cases. Each one
pulls from `rsbedcovid.Repository` and writes into PostgreSQL, and each depends on the
previous level already being stored:

```
POST /clone/province   upstream provinces          → provinces
POST /clone/city       for each stored province    → cities        (linked by province_code)
POST /clone/hospital   for each stored city        → hospitals
POST /clone/bedtype    for each stored hospital    → bedtypes      (bed_available, bed_empty)
```

Run them in that order after a fresh database. They fan out into many upstream calls, so
treat them as maintenance jobs rather than request-path work.

## 3. Reservation → invoice

`reservationUsecase.Store` — the widest use case in the codebase; it holds six
repositories.

```
1. bedtypeRepository.GetByID(bedtype_id)
2. guard: BedAvailable == 0 → error "no available bed"
3. status = pending; reservationRepository.Store
4. bedtypeRepository.UpdateAvailableBed(BedAvailable - 1)     ← reserve the slot
5. invoiceRepository.Store{
       Code:     "INV" + str.RandAlphanumericString(8),
       Total:    RESERVATION_FEE + AMOUNT_CODE,   // 150000 + 123
       AdminFee: ADMIN_FEE,                       // 1000
   }
6. userRepository.GetByID(reserver)               ← for the message text
7. userRepository.FindByHospitalID(hospital_id)   ← every admin at that hospital
8. for each admin: notificationRepository.Store{ code: "reservation" }
9. return the invoice
```

The endpoint returns the **invoice**, not the reservation — the client needs the code and
total to pay.

`AMOUNT_CODE` (123) is the unique-transfer-code convention used by Indonesian bank
transfers: it makes each invoice total distinguishable in a bank statement.

`user_id` comes from the JWT claims in the controller, so a client cannot book on behalf
of someone else even though `user_id` appears in the request DTO.

## 4. Payment

`paymentUsecase.Store`:

```
1. date = today (server clock, YYYY-MM-DD)
2. guard: Amount != RESERVATION_FEE + ADMIN_FEE → error "invalid amount"
3. paymentRepository.Store
4. reservationRepository.UpdateStatus(reservation_id, "paid")
5. reservationRepository.GetByID → hospital_id
6. userRepository.FindByHospitalID(hospital_id) → that hospital's admins
7. for each admin: notificationRepository.Store{ code: "payment" }
```

## 5. Verification

`reservationUsecase.UpdateStatusDone`, reached by `PUT /reservation/id/:id` (admin only):

```
1. reservationRepository.GetByID
2. guard: status != "paid" → error "status unpaid"
3. status = done; reservationRepository.UpdateStatus
4. bedtypeRepository.GetByID → UpdateBedEmpty(BedEmpty - 1)   ← bed now occupied
5. userRepository.GetByID(reservation.UserID)
6. notificationRepository.Store{ user_id: patient, code: "verified" }
```

This is where `bed_empty` drops — booking touched `bed_available`, verification touches
`bed_empty`. See [data-model.md](data-model.md#bedtypes) for why the two counters differ.

## Status machine

```
            POST /reservation/          POST /payment/           PUT /reservation/id/:id
  (none) ──────────────────► pending ──────────────► paid ──────────────────────► done
                              │                       │                            │
                     bed_available -= 1               │                     bed_empty -= 1
                                              (admins notified)          (patient notified)
```

`UpdateStatus` on the use case is a raw setter with no guard — only `UpdateStatusDone`
is exposed on the reservation route, so the `paid` check cannot be skipped from HTTP.

## Notifications

| Code          | Emitted by                       | Recipients                       |
| ------------- | -------------------------------- | -------------------------------- |
| `reservation` | `reservations.Store`             | all admins at the hospital       |
| `payment`     | `payments.Store`                 | all admins at the hospital       |
| `verified`    | `reservations.UpdateStatusDone`  | the patient                      |

Admins are matched with `userRepository.FindByHospitalID` — that is, `users` rows sharing
the reservation's `hospital_id`.

## Transaction boundaries — none

Each multi-step flow above is a sequence of independent repository calls with no
enclosing database transaction. A failure partway through leaves the earlier writes
committed: a reservation stored at step 3 whose invoice fails at step 5 has already
consumed a `bed_available` slot with no invoice to pay. See
[security.md](security.md#known-gaps).
