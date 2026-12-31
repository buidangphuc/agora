## Why

- A voucher with no use left reads "Đang chạy" in the seller app and "Hết lượt" in the admin app, and at its `ends_at` the seller app still calls it running while `promotion` refuses it.
- A completed order reads "Đã giao" on the buyer tab, "Hoàn thành" on the seller tab and step, and "Đã hoàn thành" on the badge.
- Staff read raw codes for the account status reason, the health of a service and tracking quality.

## What Changes

- One `voucherState` and one label table for admin and seller, with the words of admin.
- One `ORDER_STATUS_TEXT` for badges, tabs, filters and steppers of the three apps.
- Label tables for the three kinds of code in the admin app.

## Capabilities

### Modified Capabilities
- `typed-app-values`, `seller-marketing-hub`, `seller-server-paging-ui`, `seller-bulk-ship`, `ui-seller`, `ui-orders`

## Impact

`packages/web/contract` and `apps/admin`, `apps/buyer`, `apps/seller`. No contract, SQL, event or configuration change.

## Non-goals

- No move to the enums of the contract; the apps read the strings of today.
- No change to the words of returns, refunds or the provider errors of refunds.

## Non-functional requirements

- Labels are constant tables; no new call and no new dependency.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The codes come from the services. An unknown one is never echoed to the page; it reads "Không xác định".
- The words decide nothing: actions stay bound to the codes.
