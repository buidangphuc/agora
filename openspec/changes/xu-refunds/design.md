## Decisions

- **`payment` splits, for every ending.** Its row lock already orders cancels, returns and direct refunds. The split function is shared
  (`packages/go/pkg/refundsplit`), because `cod-platform-share` needs the same rule where no payment exists.
- **Cumulative floor.** Each refund gives the difference between two running totals, so parts never drift and the last one closes to 0.
- **Shipping is part of the value**, so a refund that includes shipping returns both parts.
- **`requested_amount` is a value; `amount` stays money.** Every reader of `amount` and `refunded_total` keeps its meaning.
- **A new entry type** instead of one deduction: the seller sees which part went to the buyer as xu, and the settlement view can add up.
- **Promotion learns by event.** A call from `payment` to `promotion` would be a new direction.
- **An unknown hold is parked**, because an order with xu always has one. An erased buyer has a hold without a user: it is acknowledged.
- **The order knows only the value of a return.** The exact parts are on the payment, which the order page reads. A direct refund arrives with
  both parts, so its message can name them.
- **New capability instead of deltas on eight others.** The rules for a payment without xu do not change, and several of those capabilities
  have open changes of other lanes.

## Clarifications

Owner, 2026-12-24: money comes back as money and xu as xu, in the proportion used; xu that expired meanwhile come back once for 30 days.
