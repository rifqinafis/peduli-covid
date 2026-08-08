# Peduli Covid — Code Wiki

Working documentation for the Peduli Covid API. Start with [Architecture](architecture.md)
if you are new to the codebase; jump to [API reference](api.md) if you are integrating
against it.

| Page                                     | Read it when you want to…                              |
| ---------------------------------------- | ------------------------------------------------------ |
| [Architecture](architecture.md)          | Understand the layers, the dependency rule, and wiring |
| [API reference](api.md)                  | Call an endpoint or check auth requirements            |
| [Data model](data-model.md)              | Know what a table or domain struct holds               |
| [Business flows](business-flows.md)      | Follow reservation → invoice → payment → verification  |
| [Development guide](development.md)      | Add an entity, write tests, regenerate mocks           |
| [Security notes](security.md)            | Handle secrets or review the auth model                |

## One-paragraph summary

A patient (`user` role) browses cached hospital and bed data, creates a reservation for
a bed type, and immediately receives an invoice. Paying the invoice flips the
reservation to `paid` and notifies the hospital's admins. A hospital admin (`admin`
role) then verifies the reservation, which decrements the bed count and notifies the
patient. Reference geography and bed-availability data is cloned into PostgreSQL from
an external COVID bed API through the `/clone/*` endpoints.
