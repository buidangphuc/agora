## Decisions

- **A method of its own.** Every "is it cash on delivery" and "is it online" test in the code then gives the right answer without a look at
  the total. A free order of a cash-on-delivery checkout counts as paid online: nothing is collected and it pays the normal commission.
- **An event settles it, not the browser.** Closing the tab cannot leave the order unpaid. The normal payment deadline stays, so an order
  whose event never arrives expires and gives its xu back.
- **Order of events.** `OrderPlaced` and `OrderCancelled` of one order share the key, so the settle always comes first. A cancel from
  PENDING that finds the payment PAID refunds it, as for every other late payment.
- **The xu of the credit come from the payment row**, not from the event: a missing breakdown cannot leave the seller short of xu.
- **A refund of 0.** With an amount of 0 there is no proportion. The one refund of source `ORDER_CANCEL` closes everything. The database
  accepts a refund with a requested amount of 0 for this source only.
- **No breakdown field for a mismatch.** `xu_amount` of the event is always set; the four breakdown fields stay absent when the sum is wrong.

## Clarifications

Owner, 2026-12-24: the platform funds xu; the seller is paid in full.
