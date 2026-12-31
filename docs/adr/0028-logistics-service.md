# ADR-0028 — Parcels are a service of their own, `logistics`

**Status:** Accepted by the owner on 2026-12-31 · **Date:** 2026-12-31 · **Applies:** ADR-0026 · **Relates to:** ADR-0002, ADR-0020, ADR-0027

## Context

`order` stores one shipment row at the hand-over and nothing moves it afterwards. Orders complete, and money is released, by a timer that starts with the
seller's click. The owner wants a shipping app of its own, used by an admin of shipping.

## Decision

1. **A service `logistics` in a new context `logistics`** owns parcels, their events, the cash of COD parcels and, later, the fee table. The three conditions of
   ADR-0026 hold: the admin of shipping answers for it and not the people of `order`; parcels change many times a day while orders do not; a parcel code
   is an identifier that others store.
2. **A new context, not a unit of Ordering**, because a release and a rollback are per context.
3. **`order` stays the only writer of an order.** It learns about delivery from `logistics.events` and never asks `logistics` during a request.
4. **No personal data in `logistics`.** It stores ids, provinces and amounts. The app reads name, phone and street from `order`, and the pickup address from `shop`, through the
   gateway when a parcel or a label is opened; both need `shipment.view` and are audited first. There is no second place to erase an address.
5. **A fourth web app**, `apps/shipping`, amends FE-0006. **No new role**: permissions in groups, as ADR-0027 says.

## Transactions cut

| Before, in one transaction of `order` | After |
|---|---|
| Ship: order status, shipment, first checkpoint, `OrderShipped` | Status, parcel code and `OrderShipped` stay in one transaction. `logistics` creates the parcel from the event, idempotent by order id. For some seconds the buyer sees the code without a timeline |
| Unique tracking code checked against typed input | `order` makes the code and gets a unique index on `orders.tracking_number` (today the only one is on `shipments`). Nobody types one |
| Tracking is authorised from the order row | `logistics` keeps buyer id and seller id of the parcel, both from `OrderShipped` |
| Fee computed in the process at checkout | Unchanged until fees can be edited; then `order` keeps a copy by version and still computes alone |

New: a parcel ends, and the order is cancelled or its timer starts. `logistics` commits its state with an outbox row; `order` applies it once per parcel and version.
The cancel writes its undo as ADR-0029 (draft) says; `logistics` never decides an amount. Receipt and returns are refused before delivery, so an order cannot end in another way while its parcel is on the road.

## While `logistics` is down

| Action | Effect |
|---|---|
| Browse, cart, checkout, pay, cancel before hand-over | Works |
| Seller hands over | Works; the parcel appears later |
| Buyer confirms receipt | Works for parcels already delivered |
| Automatic completion after delivery | Works for parcels already delivered; others wait, so no money is released too early |
| Tracking | A message that tracking is not available, not "no parcel yet" |
| The shipping app | Down |

While `order` is down the app shows parcels and moves them, but no address and no label.

## Alternatives

- **Keep it in `order` and add a page to `apps/admin`.** Cheapest, about a third of the work. Rejected: the owner asked for an app of its own, and money and parcels would keep one release.
- **Carrier adapters with a simulator.** Rejected for now: no carrier is planned, and one operator needs none.
- **DELIVERED as a sixth order status.** Rejected: 48 files name the present five. `delivered_at` carries the same fact.

## Consequences

- One more Go service and one more Next app in each environment. `shop` cost about 104 files and a day and a half; this one also changes checkout copy, the order lifecycle and three apps.
- An order can stay SHIPPED for as long as nobody moves its parcel. The app lists such parcels after 3 days.
- `logistics` calls only `audit`, declared in `units.yaml`. No service calls `logistics`.
