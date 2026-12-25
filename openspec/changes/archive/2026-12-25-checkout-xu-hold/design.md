## Decisions

- **Order of the reductions.** Flash price, bundle discount, shop voucher, platform voucher, shipping fee, then xu. Minimum spend and free
  shipping look at the items, so xu never cost the buyer a voucher.
- **Split.** `floor(X * payable / total)` with big integers, then one xu each to the largest fractions, ties by seller id. The rule of the
  vouchers (rest to the largest shop) could exceed what an order costs.
- **Lock order.** Erasure lock, account, hold, lot. A release reads the user id from the hold, locks the account and reads the hold again.
- **A bind that comes too late** fails the checkout with `XU_AMOUNT_CHANGED`: the buyer must look at the price again.
- **Preview.** A requested amount above the usable xu is shown lowered; only `CreateOrder` refuses. The preview is where the buyer finds the
  usable amount.
- **Reference of a return.** `<order id>:<xu returned before>`; it is unique because the returned amount only grows. Partial returns use the
  same function later.

## Clarifications

Owner, 2026-12-24: xu that expired before a cancel or a return come back once, valid for 30 more days.
