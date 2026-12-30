## ADDED Requirements

### Requirement: The buyer picks from the own and saved vouchers

The `VoucherModal` of the cart SHALL list the vouchers of `ListMyVouchers` under "Voucher của bạn", before the vouchers of the shop, without repeating a code. It SHALL leave out shop vouchers of another shop than the one the code is checked against. At checkout an own or saved platform voucher SHALL be offered in the platform slot and a saved shop voucher only in the slot of its shop. When `ListMyVouchers` fails, both SHALL show the other vouchers as before.

#### Scenario: Saved vouchers: The cart dialog lists the buyer's vouchers first

- **WHEN** a buyer with a new-user voucher, a saved platform voucher, a saved voucher of the cart's shop and one of another shop opens the dialog
- **THEN** "Voucher của bạn" lists the first three, "Voucher khả dụng" lists the other vouchers of the shop, and picking one fills the code
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `lists the buyer's vouchers before those of the shop and repeats no code`, `apps/buyer/src/app/(shop)/cart/page.test.tsx` `offers the buyer's vouchers that fit the shop of the cart`

#### Scenario: Saved vouchers: The cart works without the buyer's list

- **WHEN** `ListMyVouchers` fails while the cart renders
- **THEN** the dialog lists the vouchers of the shop and shows no "Voucher của bạn"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/cart/page.test.tsx` `keeps the shop vouchers when the buyer's list fails`

#### Scenario: Saved vouchers: A saved shop voucher is offered in the slot of its shop

- **WHEN** a buyer with a saved voucher of shop A opens the payment step with items of the shops A and B
- **THEN** its code is offered in the slot of shop A once, and neither in the slot of shop B nor in the platform slot
- **VERIFIED BY**: `apps/buyer/src/features/order/VoucherModal.test.tsx` `a saved shop voucher is offered in the slot of its shop only`
