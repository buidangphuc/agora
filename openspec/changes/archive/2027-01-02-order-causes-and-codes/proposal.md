## Why

`order` answers with finished sentences (the shipping fee, the saga view), refuses some states and limits without a
reason or without the number that the words need, and shares one reason between different causes. The apps type the
return window, the fee range and the free-shipping threshold themselves. Erasing writes a Vietnamese word into orders,
typed voucher codes are stored as typed, and the reasons of staff are prose only.

## What Changes

- The shipping fee answer is the fee, a zone, the lowest and highest fee and the free-shipping threshold; `message` is never set.
- A saga step says what happened with `SagaStepDetail`; `detail`, `current_step` and `compensation_reason` are never set.
- An order carries `return_window_seconds`; `RETURN_WINDOW_CLOSED` carries it and the end of the window.
- Every refusal of a state or a limit has a reason of its own with its numbers. New: `TRACKING_CODE_IN_USE`,
  `RETURN_ORDER_CANCELLED`, `SHOP_VOUCHER_PER_SELLER`, `VOUCHER_CODE_REPEATED`, `BUNDLE_OUT_OF_STOCK`,
  `BUNDLE_QUANTITY_INVALID`, `NOTE_TOO_LONG`, `TOO_MANY_LINES`, `QUERY_TOO_LONG`, `VARIANT_REQUIRED` and
  `VARIANT_UNKNOWN` for a cart line of a listing with variants.
- Voucher codes are stored trimmed and in upper case.
- An erased order holds empty values and `buyer_erased`.
- The seller can report cash as paid after a ruling too. Such a report does not count for the seller flag again, and `order`
  tells `payment` with `cash_ruled` that the debt stays.
- Preview, checkout and reorder refuse a line without its variant.
- A goodwill refund and a close by staff name a reason code; the note is optional and required for `OTHER`, 500 characters.
- The codes that only Go checks get a CHECK.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `order-read-access`: the saga view is codes.
- `order-service-runtime`: the fee answer, the return window, the refusals, the CHECKs.
- `dispute-holds`: the reason code of a close by staff.
- `order-checkout-correctness`: voucher codes and variants in the cart.
- `order-user-erasure`: empty values and the flag.
- `cash-refund-claims`: a report after a ruling, the close reason.
- `goodwill-refunds`: the reason code.
- `seller-cod-flags`: a report after a ruling.
- `cash-debts`, `money-reconciliation`: ruled cash that is reported stays a debt (`payment` opens the debt from the question and compares it every night).

## Impact

`contracts/platform/order/v1/order.proto` (added fields and enums only), `contexts/ordering/order`, `contexts/payment/payment`, a migration of
`order_db`, `contracts/testdata/refusal-reasons.json`. The apps get words for the new reasons in the change
`refusal-words`; until then their tests of the reason table fail for the new rows.

## Non-goals

- Words and screens of the apps.
- A second code for "change of address" among the cancel reasons: a new `CancelReason` value needs its words in
  `packages/web/contract` in the same commit.

## Non-functional requirements

- No added call to another service and no added query on a list of orders.
- The migration works on the data of dev: rows are mapped or cleaned before a CHECK is added.

## Data classification

personal data: the notes of buyers and staff, as today. Metadata of a refusal holds numbers, dates and enum names only.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of a buyer | Repudiation: a seller reports cash that was not paid | The buyer confirms or disputes, as before a ruling; the money effects are the same as on that path and a test compares them |
| Money of the platform | Repudiation: staff give goodwill or close a claim without a cause | A reason code is required and audited; `OTHER` needs a note |
| Data of a person | Information disclosure through a refusal | No id of a person, no text of a user and no contact data in metadata |
| Data of a person | Data kept after erasure | Erasure writes empty values; a test reads every masked column |
| Fee numbers | Information disclosure to a caller without login | They are public prices; the call takes no id |

## Rollout and rollback

`order` before the apps. Added fields only, so an older reader keeps working; the admin app shows no step detail until it
reads `detail_code`. A fault is fixed forward.
