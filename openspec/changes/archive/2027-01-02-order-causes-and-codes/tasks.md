## 1. Contract, reasons and numbers
- [x] 1.1 Fields and enums in `order.proto` with their contract tests
- [x] 1.2 Fee answer as zone and numbers, saga view as codes
- [x] 1.3 Return window on the order and in `RETURN_WINDOW_CLOSED`
- [x] 1.4 A reason with its numbers for every refusal of a state or a limit; rows in `refusal-reasons.json`

## 2. Behaviour
- [x] 2.1 Voucher codes trimmed and upper case, also in the check for a repeated code and in the events
- [x] 2.2 Erasure writes empty values; `Order.buyer_erased`
- [x] 2.3 `REPORT_CASH_PAID` from SELLER_OWES_RULED, money effects compared with the path before a ruling
- [x] 2.4 Goodwill reason and close reason: refused when UNSPECIFIED, note optional up to 500 and required for OTHER, read back on `OrderUndo`
- [x] 2.5 `AddToCart` of a listing with variants without a variant is refused with a reason
- [x] 2.6 Migration with CHECKs on the code columns, after the rows are mapped or cleaned
- [x] 2.7 The FEATURES entries of the scenarios of part 2
- [x] 2.8 A report after a ruling stays out of the flag count; `cash_ruled` on `UndoMoney` and `UndoMoneyRepeated`
- [x] 2.9 Checkout, preview and reorder check variants; old erased rows and voucher codes are cleaned
- [x] 2.10 `payment`: open and expect the debt at SELLER_SAYS_PAID with `cash_ruled` (`cash-debts`, `money-reconciliation`), with their tests and scenarios

