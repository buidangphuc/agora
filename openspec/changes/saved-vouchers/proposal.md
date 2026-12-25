## Why

A buyer sees public vouchers on `/vouchers` but cannot keep one. The code has to be remembered and typed again at checkout.

## What Changes

- `promotion` gains `SaveVoucher` and `UnsaveVoucher` for any signed-in user. Both can be repeated.
- `ListMyVouchers` returns the vouchers the buyer owns and, after them, the ones the buyer saved, with the flag `saved`.
- The voucher card has the buttons "Lưu" and "Đã lưu". A visitor goes to the login page and comes back.
- The voucher dialog in the cart lists the buyer's own and saved vouchers. The checkout offers a saved shop voucher in the slot of its shop.
- The erasure of a user deletes the saves.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `my-vouchers`: saving, and saved vouchers in the list.
- `edge-route-policy`: two calls for signed-in users.
- `promotion-user-erasure`: saves are deleted.
- `ui-discovery`: the page may show a save control, because it has a backend now.
- `promo-vouchers`: the evidence of the hub.
- `ui-cart-checkout`: the buyer's vouchers in the cart dialog and in the checkout slots.

## Impact

`contracts/platform/promotion/v1` (two RPCs, one field), `promotion` (migration `0008_voucher_saves`), `edge/gateway`, `apps/buyer`.

## Non-goals

- Reserving a voucher for the buyer who saved it.
- Saving from the shop page. The RPC accepts a shop voucher, but only `/vouchers` shows the button.

## Decisions

- A save is a row of its own, not a copy of the voucher, so a change of the voucher is visible at once.
- Saving reserves no quota. A saved card says that the voucher can run out.
- A save of a voucher that is stopped or has ended does not count for the limit of 100 and is deleted at the next save. Otherwise saves that the buyer cannot see would block new ones.
- The button shows only for a voucher that `ListMyVouchers` would return, so that a saved voucher never disappears after a reload.

## Non-functional requirements

- Performance: one indexed join per list, at most 50 rows returned.
- Availability: when `ListMyVouchers` fails, the page and the cart show the public vouchers as before.
- Compatibility: additive contract.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `voucher_saves.user_id`, `voucher_id`, `saved_at` | `promotion_db` | personal | show the buyer the vouchers they kept | until the buyer removes the save, the voucher is deleted or the user is erased |

No log line carries the user id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Saves of a buyer | Information disclosure: another user reads or changes them | the user is the principal, never a request field |
| Vouchers bound to a buyer | Information disclosure: the save call tells whether a private voucher exists | `NOT_FOUND`, as for an unknown id |
| Table | Denial of service: a user saves without end | at most 100 live saves per user |
| Erased user | Tampering: a late save brings data back | same lock and check as every write of a user |
