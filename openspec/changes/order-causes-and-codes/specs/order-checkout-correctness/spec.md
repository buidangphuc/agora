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

### Requirement: Checkout and reorder never take a line without its variant

Preview and checkout SHALL refuse, before anything is held, a selected line of a listing with variants that names none (`VARIANT_REQUIRED`) or one that the listing does not have (`VARIANT_UNKNOWN`), with `listing_id` and `cart_item_id` in the metadata. When the same call has just dropped a bundle tag, preview and checkout SHALL answer the price change first. A reorder SHALL check all lines before it writes the first, and its refusal SHALL name the `listing_id`.

#### Scenario: A cart line without its variant
- **WHEN** a selected cart line names no variant, or one that is gone, of a listing with variants
- **THEN** preview and checkout are refused with the line named and nothing is reserved
- **VERIFIED BY**: `contexts/ordering/order/internal/order/checkout_variant_test.go` `TestACartLineWithoutItsVariantIsNotSold`

#### Scenario: A dropped bundle is told before a missing variant
- **WHEN** a listing of a bundle in the cart has gained variants and the buyer checks out
- **THEN** the bundle tag is dropped and the answer is the price change, not the missing variant
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_checkout_unit_test.go` `TestADroppedBundleIsToldBeforeAMissingVariant`

#### Scenario: A reorder with a refused line
- **WHEN** the second line of a past order can no longer be added
- **THEN** the reorder is refused with its listing and the cart does not change
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cart_test.go` `TestAReorderWithARefusedLineAddsNothing`
