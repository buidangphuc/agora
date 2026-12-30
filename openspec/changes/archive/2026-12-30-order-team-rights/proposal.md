## Why

An order can be handled only by an owner with `admin` and `order.admin`, and only by somebody who already knows its id: there is no list of orders, no order page and no queue of returns in the admin app. Step P3 of `plans/core-entities/staff.md`.

## What Changes

- Seven staff permissions: `order.view`, `order.edit`, `order.force_cancel`, `return.view`, `return.decide`, `cod_flag.view`, `cod_flag.decide`. `order` and the gateway ask for them instead of `admin` and `order.admin`.
- `ListOrdersForStaff` and `ListReturnsForStaff`, each with filters and an index.
- Opening an order that is not one's own is audited as `order.staff_view`, because it shows the address and phone of the buyer.
- The admin app gets the area "Đơn hàng": search and list, one order, the queue of returns, and the COD flags, which leave `/admin/cases`.

## Capabilities

### New Capabilities
- `order-staff-access`: who of the staff reads and changes orders, returns and COD flags, and the two lists

### Modified Capabilities
- `edge-route-policy`
- `admin-area-navigation` (new in the open change `staff-groups-voucher-team`; this change only adds)
- `order-read-access`, `order-admin-audit`, `return-refund-settlement`, `audit-query-contract`, `order-dispute-refund`, `order-service-runtime`, `order-completion-lookup`
- `seller-cod-flags` (new in the open change `cod-refund-abuse`)

## Impact

Contract: 2 RPCs, one audit action, seven permissions. `order`: migration `0003` with indexes only. Release order: `audit`, `identity`, then `ordering edge admin`; the owner signs in again after `identity`. Archive `staff-groups-voucher-team`, `cod-refund-abuse` and `shop-service` before this change.

## Non-goals

- Payments, refunds at the provider and the wallet of the seller on the order page: `payment` asks for `admin` until step P6. The page shows what the order itself holds.
- Search by name, phone or product: names and phones belong to `identity`, which gets `user.view` in step P5.
- Cancelling for the buyer with another reason than a forced cancel; approval by a second person.
- Taking the scope `order.admin` out of the token: step P8. It opens nothing in `order` any more.

## Non-functional requirements

- Both lists read one page through an index and never count all rows.
- The audit write is bounded by the present 2 seconds and fails closed.

## Data classification

Personal: name, phone and address of the buyer on one order. The list of orders returns none of them. An audit entry holds the order id, never contact data. The text of a return reason is shown to `return.view`.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Contact data of buyers | Information disclosure: a member collects addresses | The list holds none; every opened order is audited and refused without the entry |
| Money | Elevation: `order.edit` decides about a refund | A return asks for `return.decide`; the table test calls every RPC with every single permission |
| Orders | Elevation: a permission name in the token of a service | Staff permissions count only for a principal of type user |
| Changes | Repudiation: a staff call takes the unaudited path of a seller | The same condition opens the staff path and switches on the audit |
