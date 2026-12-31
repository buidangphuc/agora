# Lane briefs of L3 and L5

One brief per lane: P base, W words, F the order after the hand-over, H hand-over, N notices, E events in, B buyer, S seller, A admin, T seed and e2e. They were checked against the code after money step M4 and by two reviewers.

**These briefs win over the sections L3 and L5 of `../packages.md` wherever the two differ.**

## Merge order

P, W, F, H, (D is done: `GetDeliveryDetails` is on `main` since L3b), N, E, then B, S, A, T, then L6.

- P is merged before any other lane starts. W starts after P; B, S and A start after W.
- F, H, N and E are written side by side. Step 1 of F (`ErrUndoImpossible`, `HangsAfter`) is already on the integration branch; the wiring of E waits for the whole of F.
- T is merged last, because its scenarios need every lane.

## Shared files, owner per phase

| File | First | Then |
|---|---|---|
| `contracts/**` | P | E: only `event_types_contract_test.go`, both entries of `ParcelMoved` |
| `packages/web/contract/src/views`: `labels/**`, `notifications.ts`, `enum-coverage.test.ts` and their tests | P | nobody |
| the same folder: `orders.ts` | P (`CLOSED`) | W |
| the same folder: `parcels.ts`, `cancelReasons.ts` | W | nobody |
| `O/store/order.go`, `O/store/saga.go`, `O/rpc/errors.go`, migrations | P | nobody |
| `O/order/order.go`, `O/rpc/order.go`, `O/rpc/reasons_test.go`, `O/store/{handover,shipment}.go`, `O/order/{handover,shipment}.go` | P | H |
| `O/store/order_status.go`, `O/store/fake/order.go`, `O/order/receipt.go`, `O/rpc/receipt.go` | P (moves) | F |
| `O/store/parcel.go`, `O/order/parcel.go`, `O/rpc/saga.go` | F | nobody |
| `O/app/auto_complete_window_test.go` | F | H: drops the typed code |
| other tests of `O/app` | F: deliveries on seeded orders; H: what its signatures force | E |
| `O/app/app.go`, `O/config/**`, `O/store/order_stock.go`, `infra/observability/**`, `docs/runbooks/**` | E | nobody |
| `infra/compose/topics.txt`, `redpanda.yaml` | P | nobody |
| `notice_code_pg_test.go` of `notification` | P | nobody; the rest of that context is N's |
| refusal rows of the three apps | P | B, S, A |
| `openspec/changes/parcel-in-the-apps` | W: proposal, tasks, `typed-app-values` | B, S, A: their own deltas |
| `VERIFIED BY` and FEATURES entries of the three scenarios of F and the one of N | F, N: a Go test, `not-testable` | T: the feature file, `automated` |
| `contexts/ordering/order/{FEATURES.yaml,README.md}` | each lane: its own entries, next to related ones, never at the end | |

`O/` = `contexts/ordering/order/internal/`.

## Facts of M4 that matter

- A cancel borne by AGORA, paid online: the seller ends at G - S - C + F until logistics wave 3. COD (channel NONE): G - S.
- `payment` looks at channel NONE, CANCEL and AGORA, not at the payment method. AGORA is passed only for LOST and DAMAGED from SHIPPED; else an unpaid online order would pay the seller.
- `payment` does not read the actor. It is released with `UNDO_ACTOR_DELIVERY = 7` before `order`.
- A CANCELLED order is released when all its undos are BOOKED, whatever its open claims. So open claims are closed before `decideUndo`.
- `payment` can answer REFUSED; the money stays held and `UndoRefused` fires.
- Lines of the branch `chore/generic-payment-names` are not ours: the block THANH TOÁN of `ConsumerShell.tsx`, the payment options, checkout and `views/payment.ts`, and one fixture word in three seller tests. B, S, W and T name them.

## Decided by the owner on 2027-01-01

The way out for staff (F step 13, A step 5, E step 10, comment of P): a SHIPPED order without delivery can be force cancelled only 14 days after its hand-over, and never when its parcel is lost, damaged or delivered: there the cause is fixed and the dead letter sent again. A dead letter lives 7 days, so a lost or delivered parcel that is found by the 14-day count can no longer be sent again; the alert has to be handled first.
