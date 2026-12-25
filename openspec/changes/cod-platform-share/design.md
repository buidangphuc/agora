## Decisions

- **Full amounts in both events.** No flag for "before or after the completion": a ledger adds up in any order. A reversal without a completed
  order is stored and books nothing.
- **Credit and reversal in one change.** A platform voucher on a cash-on-delivery order exists today; the share without its reversal would
  leak money at once.
- **`cod_shares` keeps xu and voucher apart**, although the seller gets one entry: the review of xu income in `checkout-xu-ui` needs the xu.
- **Valued once, under the order row lock.** Three ways can race; the lock and `valued_at` leave one winner. The reject is a
  compare-and-set that also asks for `valued_at IS NULL`.
- **Each valued return counts, whatever its later status.** The running total is the sum of the valued returns, so the last one closes
  cash, xu and voucher share.
- **The xu do not go through `payment`:** it has no transaction for the order, and `order` already calls `promotion`.
- **A ruling leaves the xu to the sweep.** The dispute consumer has no client for `promotion`; the sweep runs within a minute.
- **`GetUserObligations` does not change:** an approved return counts for the seller already, and an erased buyer has no xu account.
- **Before it is valued** a return shows the parts it would have now, computed at read.

## Clarifications

Owner, 2026-12-24: the platform funds xu; the seller is paid in full. Xu return in the proportion used.
