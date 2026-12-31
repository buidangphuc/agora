# Packages of logistics, wave 1

Details for [plan.md](plan.md). Rules for the builders: `.claude/skills/wave-build/RULES.md`. The files held by the money design are listed at the top of [../typed-codes/packages.md](../typed-codes/packages.md); no package here edits them before M4.

| Package | Waits for |
|---|---|
| L1 contract, L2 service | C1 of typed codes |
| L4 app | L2 |
| L3 order, L5 buyer and seller, L6 names | M4 of the money design, L2 |

L1, L2 and L4 can merge before L3: without the new fields of `OrderShipped` no parcel is created, so nothing changes for users.

## L1. Contract

Only additions.

1. `contracts/platform/logistics/v1/logistics.proto`
   - `ParcelState` { AWAITING_PICKUP, PICKED_UP, IN_TRANSIT, OUT_FOR_DELIVERY, DELIVERED, DELIVERY_FAILED, RETURNING, RETURNED, CANCELLED, LOST, DAMAGED }; `ParcelDirection` { TO_BUYER, TO_SHOP }; `ParcelReason` { NO_ANSWER, REFUSED, WRONG_ADDRESS, RESCHEDULED, PICKUP_FAILED, OTHER };
     `MoveRefusal` { VERSION_CHANGED, MOVE_NOT_ALLOWED, REASON_REQUIRED, NOT_FOUND }.
   - `Parcel`: code, direction, order id, return id, buyer id, seller id, shop id, state, version, attempts, from and to province, amount to collect, goods value, promised, last moved and delivered times, `allowed_moves` (repeated `ParcelState`, computed by the server).
   - `ParcelEvent`: version, state, reason, note, time. The actor id is returned to staff only.
   - RPCs: `ListParcels` (filter by states, province, shop, dates, late, stuck; page token; exact search by code or order id), `GetParcel`, `GetParcelStats`, `MoveParcel`, `MoveParcels` (at most 50, one result per parcel with a refusal or the parcel), `GetTracking` (by code or order id; no actor, no note).
   - Event `ParcelMoved`: code, direction, order id, return id, buyer id, seller id, state, version, reason, attempts, amount to collect, time. `logistics.events` is keyed by order id.
2. `order.proto`: on `OrderShipped` the fields shop id, from and to province, payment method, amount to collect, goods value, currency, promised time. Filled by L3. Cancel reasons PARCEL_RETURNED, PARCEL_LOST, PARCEL_DAMAGED, PICKUP_FAILED on `CancelReason`; `Order.delivered_at`. The comment says that a buyer can never send
   these four reasons; `CancelOrder` refuses them today only by a list, so L1 adds them to that list in `internal/rpc/order.go` with a red test. That file is not held.
3. Permissions `shipment.view`, `shipment.edit` (area `shipping`): the JSON list, `staffperm`, the labels of admin. Audit action `parcel.move`, target `parcel`.
4. `GetDeliveryDetails` of `order` comes with L3.

**Proof.** Contract tests; the guard on fixed sets stays green without a new entry in its allow list, except for the parcel code.

## L2. The service

`contexts/logistics/logistics`, port 50069, database `logistics_db`, by the skill `new-go-service` (read `.claude/skills/new-go-service/SKILL.md` and do every step, a new context included). Stub nothing that the skill lists.

1. Tables `parcels`, `parcel_events`, `cod_cash`, `processed_events`, outbox, as in `design.html`. States and reasons are the text of `enumtext` with a CHECK. One parcel to the buyer per order; `parcel_events` unique on (code, version) and on (code, request key); `cod_cash` has the code as key and its amount never changes. No name, phone, street or note about
   a person; the note of a move is at most 200 characters.
2. One table of moves in the domain package: from, to, reason needed, final. `allowed_moves` and `MoveParcel` read the same table. The third failed attempt leaves only RETURNING, LOST and DAMAGED.
3. `MoveParcel` checks the permission, writes the audit event first and fails closed, then in one transaction: compare-and-set on state and version, event row, `cod_cash` at DELIVERED when an amount is to be collected, outbox row. The same request key answers the stored result; the same key with another move is refused.
4. Consumer of `OrderShipped`, group `logistics.orders`: makes the parcel once per order. An event without the new fields is acknowledged and logged as skipped, because `order` fills them only from L3 on.
5. Consumer of `UserErased`: buyer and seller ids become the same hash that `shop` uses, with a marker.
6. `GetTracking`: the buyer or the seller of the parcel, or `shipment.view`. Everybody else gets NOT_FOUND, so a guessed code tells nothing.
7. Stuck = not final and no move for 3 days (setting `PARCEL_STUCK_AFTER`). Late = not final and the promised time has passed.
8. Gateway routes for all six RPCs; the five staff RPCs are gated there too.
9. The guard `sqlguard` runs over the store.

**Proof.** Table test of every pair of states; two moves at once on one version: one wins, the other gets VERSION_CHANGED (real store); a redelivered event makes one parcel; audit down: nothing moves; a buyer cannot read the parcel of another one. `make check UNIT=contexts/logistics/logistics` with stores, nothing skipped; `parts.py repo` and
the GitOps tests green.
**Lens for the review.** Races, a move without audit, a second way to change a state, personal data in rows, events or logs, a forgotten form of the new context.

## Agreed with the money design, for L3

- Migration in `contexts/ordering`: number 0007 or later; 0006 belongs to money step M2.
- `UndoActor`: DELIVERY takes the value 7. The cancel path of M2 writes the undo in `updateStatusTx` (`store/order_status.go`) and takes the actor from the cancel reason, so each of the four parcel reasons needs its row there.
- Because the reason decides the actor, `CancelOrder` accepts only the reasons a buyer may give, by an allow list, so that a reason added later is refused. This lands with L1, before the branch is merged.
- M2 replaces `UpdateReturnStatus` by `DecideReturn` and deletes two values of `ReturnStatus`; the return screens and e2e helpers change there and not here.
