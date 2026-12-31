## Why

- A parcel never moves today, and an order completes without a delivery (`plans/logistics/plan.md`).
- The `logistics` service, its app and the changes of `order` need one contract before they can be built.

## What Changes

- New package `platform.logistics.v1`: `LogisticsService` with six calls, the enums of a parcel and the event `ParcelMoved`.
- `OrderShipped` gets the fields a parcel is made from; `Order` gets `delivered_at`; `CancelReason` gets four delivery reasons.
- `CancelOrder` refuses the four delivery reasons from a buyer.
- Staff permissions `shipment.view` and `shipment.edit` (area `shipping`), audit action `parcel.move` on target `parcel`, and their labels in the admin app.

## Capabilities

### New Capabilities
- `logistics-contract`

### Modified Capabilities
- `audit-query-contract`: the scenario of the voucher deletion no longer names a number of actions.

## Impact

`contracts` (additions only), `packages/go/pkg/staffperm` and `auditx`, `order` (`CancelOrder`), the admin app's labels.

## Non-goals

- The `logistics` service, its gateway routes and its app; later packages add them.
- `GetDeliveryDetails` of `order`, and filling the new fields of `order`.

## Non-functional requirements

- No runtime cost: nothing serves or sends the new messages yet.

## Data classification

Nothing new is collected or stored. `Parcel`, `ParcelEvent` and `ParcelMoved` carry account ids, order ids, provinces and amounts, and no name, phone or street. The note of a move is free text typed by staff and is not in the event or in tracking.

## Threat model

- A buyer who sends a delivery reason could make a cancel look like a lost parcel, which later moves money: `CancelOrder` refuses the four reasons.
- `shipment.view` and `shipment.edit` are granted only through staff groups; no call is served yet.
- Until `logistics` writes it, the contract test lists `parcel.move` and `parcel` as catalogue names without a writer, and fails once they are written and still listed.
