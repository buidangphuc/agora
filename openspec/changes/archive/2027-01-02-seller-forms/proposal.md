## Why

The seller forms lose typed work without asking, do not lead to the wrong field, write money without separators and have no field for the brand, origin and weight that `listing` stores.
This is package SELLER-FORMS of `plans/ui-system/plan.md`, section 5.5. The findings are those of `plans/ui-system/findings.json` with `SELLER-FORMS`.

initiative: ui-system

## What Changes

- The listing form, new and edit: brand, origin and weight; `MoneyField` for its prices; character counters; focus on the first wrong field; a warning before unsaved work is lost.
- The other five forms (shop profile, voucher, flash sale, ad, combo): the same warning and focus; `MoneyField` for every money field; whole amounts only.
- One listing picker in place of the three.
- One rule for messages: a failure stands where the seller decided, a success is confirmed once; the text of a thrown upload error is not shown.
- Limits come from `FIELD_LIMITS`, the featured limit from the plan.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ui-seller`: the listing form and the other seller forms.
- `seller-marketing-hub`: the confirmation dialog and its spelling.
- `seller-shop-customisation-ui`: the featured limit of the plan.
- `seller-listing-status-ui`: a save that ends pending is shown in the form.

## Impact

`apps/seller`, and in `packages/web/contract` the view of a listing carries brand, origin and weight. No proto, no service.

## Non-goals

- Filtering by brand and showing the attributes to a buyer: `buyer-forms`.
- Material and package size: no field in the contract.
- A warning on the back button: `useLeaveGuard` does not cover it.

## Non-functional requirements

- Every control is at least 44 px high.
- A list of brands that cannot be read does not stop the form, and a saved brand stays.
- No new dependency.

## Data classification

Public product data. No personal data is added and nothing new is logged.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Listing attributes | Tampering: a client sends another brand code, country or weight | `listing` checks each again; the form limit is only help |
| Listing attributes | Loss: an update without the fields empties them | Every save sends the four values |
| Money | Mistake: a wrong amount is typed | `MoneyField` groups the digits and reads the amount back |
| Typed work | Loss: a link or a closed tab drops it | `useLeaveGuard` asks first |
| Typed brand | Spam or contact data in public text | `listing` screens it with the title |

## Rollout and rollback

Part of the one pull request of the initiative. A fault is fixed forward or the commit is reverted.
