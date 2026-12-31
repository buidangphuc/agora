## Why

The order now follows its parcel, but the apps still read the old shipment: a delivered order reads "Đang giao hàng", receipt and return are offered before delivery, sellers and staff type a tracking code, and a cancel for a lost parcel says that the stock went back (plan `plans/logistics`, package L5, lanes W, B, S and A).

## What Changes

- Shared web views: the state text of a delivered order, the view of a tracking answer and the words of a cancelled order per reader.
- Buyer app: the parcel journey from `GetTracking`, receipt and return only after delivery, order steps that follow payment and delivery.
- Seller app: hand-over without a typed code, single and in bulk; the parcel tab reads `GetTracking`.
- Admin app: one hand-over button, no completion by staff, code and time of delivery, forced cancel of a shipped order that hangs, goodwill refund of a cash order after delivery.
- No app calls `CreateShipment`.

## Capabilities

### Modified Capabilities
- `typed-app-values`: the words of a cancelled order.
- `ui-orders`: parcel journey, badge, order steps, cancel by delivery.
- `order-lifecycle-ui`: receipt and return after delivery.
- `ui-seller`: hand-over and parcel tab.
- `seller-bulk-ship`: bulk hand-over without codes.
- `order-staff-access`: the order team page of the admin app.

## Impact

`packages/web/contract`, `apps/buyer`, `apps/seller`, `apps/admin`.

## Non-goals

- A change of a service, the contract or the database.
- A new component.
- Removal of `ViewShipment` and `mapShipment` from the web contract (a later removal change).
- The delivery time in the staff order lists.

## Known limits

- The note of a cancelled order does not count goodwill refunds that staff gave before the cancel. It can then say that the paid money or the xu will be returned when only a part, or nothing, is still to come. Open for the plan owner.

## Non-functional requirements

- A missing parcel and an outage of `logistics` read differently, and an outage does not hide the order.
- The apps ask for a parcel only for an order with a tracking number.

## Data classification

internal: parcel codes, states, reasons, times and amounts. No personal data is added.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Parcel of an order | Information disclosure: a user reads the parcel of another | `logistics` checks the caller; the apps send only the order id |
| Receipt of an order | Tampering: confirmed before delivery | `order` refuses with `ORDER_NOT_DELIVERED`; the button is not offered |
| Hand-over | Tampering: a typed or repeated code | No field; `order` makes the code |
| Forced cancel | Elevation of privilege: staff end a parcel on the road | `order` decides under its lock; the button follows the same 14 days |
| Money words | Repudiation: a buyer is promised money that was never paid | Money and xu are named only when the order had them |

## Rollout and rollback

Released after the services of L3. No migration and no new setting. Rollback is the previous version of the apps.
