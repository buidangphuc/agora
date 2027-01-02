## ADDED Requirements

### Requirement: A voucher code is stored in one form

`order` SHALL store and send a voucher code trimmed and in upper case, and SHALL compare codes in that form.

#### Scenario: A code typed in lower case
- **WHEN** a buyer orders with ` save10 `
- **THEN** the order and its events carry `SAVE10`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/voucher_code_test.go` `TestAVoucherCodeIsStoredUpperCaseAndTrimmed`

#### Scenario: One code in two spellings
- **WHEN** a checkout names `save10` and `SAVE10`
- **THEN** it is refused with `VOUCHER_CODE_REPEATED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/voucher_code_test.go` `TestACodeInTwoSpellingsIsARepeat`

### Requirement: A listing with variants is added with a variant

`AddToCart` SHALL refuse a listing that has variants when no variant is named, with a reason.

#### Scenario: No variant named
- **WHEN** a buyer adds a listing with variants without a variant
- **THEN** the call is refused with a reason and the cart is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cart_input_test.go` `TestAListingWithVariantsNeedsAVariant`
