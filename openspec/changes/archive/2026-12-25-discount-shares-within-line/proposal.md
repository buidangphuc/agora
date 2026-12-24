## Why

- The bundle discount and the platform voucher are split with an int64 product. For valid prices the product overflows: two listings of 1000000000 VND with a discount of 200000000 and quantity 50 get the discounts -4223372036 and 14223372036. The sum stays right, so no check noticed it.
- The rounding rest goes to one line whatever its value. A cheap last line of a bundle, or the largest group of a voucher that covers nearly the whole selection, gets a discount above its own value. The line is then worth less than zero, and a group total clamped at 0 no longer adds up to what the voucher leaves to pay.

## What Changes

- Both splits compute `total * part / whole` with big integers.
- The rest of a bundle goes to the last line up to the value of that line, then to the line before it.
- The rest of a platform voucher goes to the largest group up to its items subtotal, then to the next largest, ties to the lowest seller id.
- Every split whose rest already fitted keeps its result.

## Capabilities

### Modified Capabilities
- `order-bundle-checkout`, `order-multishop-checkout`

## Impact

`contexts/ordering/order` (`internal/order`). No contract, database, event or configuration change.

## Non-goals

- A shop voucher and a platform share that together exceed a group stay clamped at a total of 0. What the paid event reports then is a separate decision.

## Non-functional requirements

- No new dependency and no extra request. The split stays linear in the number of bundle lines, and sorts the groups of one checkout.
- The result does not depend on the order in which the groups arrive.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- A seller can no longer price listings so that a line carries a negative discount, which moved money between lines and groups.
- Prices, bundle price and voucher discount still come from the owning services, never from the request. Authorization rules are unchanged.
