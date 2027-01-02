## Why

A buyer who gave a wrong delivery address cancels with the same code as one who changed their mind, so the two cannot be
counted apart. `promotion` sends the minimum spend of a refused voucher, but the checkout quote of `order` drops it, so
the buyer is not told how much is missing.

## What Changes

- New `CancelReason` value `CANCEL_REASON_WRONG_ADDRESS` (13), accepted from a buyer, in the CHECK of `orders`, with its
  words and its own choice in the cancel dialog. The `changed_mind` choice no longer names the address.
- `order.v1.VoucherQuote` gains `min_spend` (8), set with `VOUCHER_REFUSAL_BELOW_MIN_SPEND`; the checkout shows it.

The ruled cash that a seller reports (the third part of this package) belongs to `order-causes-and-codes`, task 2.10.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `order-lifecycle-contract`: the new cancel reason.
- `order-lifecycle-ui`: the choices of the cancel dialog.
- `checkout-contract`: the minimum spend on a voucher quote.
- `checkout-coherence-ui`: the words of a voucher below its minimum.

## Impact

`contracts/platform/order/v1/order.proto` (an added enum value and field), `contexts/ordering/order`, migration
`0016_wrong_address_cancel` of `order_db`, `apps/buyer`, `packages/web/contract`.

## Non-goals

- Dropping the label text that the cancel dialog still sends in `reason`, which `order` does not read.
- The minimum spend in the dialog that checks a typed voucher against `promotion`.

## Non-functional requirements

- No added call to another service and no added query.
- The new CHECK allows every row that the old one allows.

## Data classification

No personal data: a code and a price rule of a voucher.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Cancel statistics | Tampering: a buyer sends a system reason | `order` keeps the allow-list; the new value is the only one added to it |
| Voucher rule | Information disclosure: the minimum spend of a voucher | It is sent only with the refusal of a code that the buyer typed, and public voucher lists already show it |

## Rollout and rollback

`order` with its migration before the buyer app. The down migration maps the new reason to `OTHER`.
