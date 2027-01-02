## 1. Contract, reasons and numbers
- [x] 1.1 Fields and enums in `order.proto` with their contract tests
- [x] 1.2 Fee answer as zone and numbers, saga view as codes
- [x] 1.3 Return window on the order and in `RETURN_WINDOW_CLOSED`
- [x] 1.4 A reason with its numbers for every refusal of a state or a limit; rows in `refusal-reasons.json`

## 2. Behaviour
- [ ] 2.1 Voucher codes trimmed and upper case, also in the check for a repeated code and in the events
- [ ] 2.2 Erasure writes empty values; `Order.buyer_erased`
- [ ] 2.3 `REPORT_CASH_PAID` from SELLER_OWES_RULED, money effects compared with the path before a ruling
- [ ] 2.4 Goodwill reason and close reason: refused when UNSPECIFIED, note optional up to 500 and required for OTHER, read back on `OrderUndo`
- [ ] 2.5 `AddToCart` of a listing with variants without a variant is refused with a reason
- [ ] 2.6 Migration with CHECKs on the code columns, after the rows are mapped or cleaned
- [ ] 2.7 The FEATURES entries of the scenarios of part 2
