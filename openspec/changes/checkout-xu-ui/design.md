## Decisions

- **A completed cash-on-delivery order counts as a first purchase** when its `total_amount` is above 0. An order that a voucher or xu paid in
  full does not.
- **The refusal comes before the saga reserves anything**, after the replay of an idempotency key.
- **`xu_usable` is 0 with a reason** instead of a new flag, so an old client shows nothing wrong.
- **The switch asks for more than anyone has.** The preview cuts the amount to what is usable, so the page needs one call.
- **The switch starts off.** Nobody spends xu without a choice.
- **`cod_shares` becomes `cod_sales`** and keeps every completed cash-on-delivery order with its cash. Without the cash the share of xu in the
  sales of a cash shop would look far too high. The table is not on `main` yet, so its migration is changed in place.
- **Xu income** is what the platform paid for xu in the window, less what refunds took back. Sales are money plus xu, less refunds. The cash
  that a seller returns outside the system is not known and stays in the sales.
- **The link of a marked payout goes to the seller on the user page.** The admin app has no list of orders.
- **Counters are added where an entry is written.** A sum over `xu_entries` would shrink with every erased account.
- **No overlay for `XU_CHECKIN_AMOUNT`:** the scenarios give xu through the reward event, as the other xu scenarios do.

## Clarifications

Owner, 2026-12-24: an account can spend xu only after one completed order that was paid at least partly with money; the checkout says why.
