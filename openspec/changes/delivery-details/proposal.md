## Why

Staff of the carrier deliver a parcel and need the name, phone and street of the recipient. `logistics` holds no personal text, so the app asks `order`, which keeps the copy of the address (ADR-0028).

## What Changes

- New RPC `OrderService.GetDeliveryDetails` with the items of the parcel and no price.
- New audit action `order.delivery_view` and refusal `ORDER_NOT_HANDED_OVER`.
- The gateway forwards the call for `shipment.view` only.
- `order` answers it while the order is SHIPPED, after an audit row.
- The parcel page of the shipping app shows the receiver and the items.

## Capabilities

### Modified Capabilities
- `order-staff-access`: the call, its refusal and its gate at the edge.
- `audit-query-contract`: the new action.
- `shipping-app`: the parcel page.

## Impact

`contracts`, `packages/go/pkg/auditx`, `edge/gateway`, `contexts/ordering/order`, `apps/shipping`, `apps/admin` (one label).

## Non-goals

- A price or a total in the answer. A cache of the answer.

## Non-functional requirements

- `buf breaking` against `main` passes; no field, value or RPC changes its name, number or type.

## Data classification

personal data: name, phone and street of the recipient. They travel only in the response of this call.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Address of a buyer | Elevation of privilege: a buyer, seller or other staff reads it | The edge forwards only `shipment.view`; `order` checks again |
| Address of a buyer | Information disclosure: staff read old orders | Only a SHIPPED order answers, else `ORDER_NOT_HANDED_OVER` |
| Action of staff | Repudiation | `order.delivery_view` is audited first and fails closed |

## Rollout and rollback

Additive, no migration. An app released before `order` shows "Chưa tải được địa chỉ". Rollback is the previous version.
