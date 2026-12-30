## ADDED Requirements

### Requirement: A voucher refusal is a value of one closed set

`platform/promotion/v1/voucher_refusal.proto` SHALL define `enum VoucherRefusal` with `VOUCHER_REFUSAL_UNSPECIFIED = 0`, `CODE_REQUIRED = 1`, `CODE_NOT_FOUND = 2`, `INACTIVE = 3`, `NOT_STARTED = 4`, `EXPIRED = 5`, `BELOW_MIN_SPEND = 6`, `WRONG_SELLER = 7`, `QUOTA_EXHAUSTED = 8`, `NOT_ELIGIBLE = 9`, `PER_USER_LIMIT = 10`, `RESERVATION_RELEASED = 11`, `UNAVAILABLE = 12`, `NOT_IN_CHECKOUT = 13` and `WRONG_SLOT = 14`, each with the prefix `VOUCHER_REFUSAL_`. `promotion` sets the values up to 11; `order` adds the last three. `ValidateAndReserveResponse.refusal` (7) and `VoucherQuote.refusal` (7) SHALL be set exactly when `valid` is false. Their text field `reason` SHALL be deprecated and never set.

#### Scenario: Checkout contract: Voucher refusals have fixed names and numbers
- **WHEN** the descriptor test reads `VoucherRefusal`
- **THEN** its names and numbers are exactly the list above
- **VERIFIED BY**: `contracts/platform/promotion/v1/voucher_refusal_compat_test.go` `TestVoucherRefusalHasFixedNamesAndNumbers`

#### Scenario: Checkout contract: The text of a voucher refusal is deprecated
- **WHEN** the descriptor test reads `ValidateAndReserveResponse` and `VoucherQuote`
- **THEN** `reason` is deprecated and `refusal` has the type `VoucherRefusal` in both
- **VERIFIED BY**: `contracts/platform/promotion/v1/voucher_refusal_compat_test.go` `TestTheTextOfAVoucherRefusalIsDeprecated`

#### Scenario: Checkout contract: The order service passes the refusal of promotion on
- **WHEN** a checkout is previewed and placed with a voucher that `promotion` refuses, and with one in the wrong slot
- **THEN** the quote carries the refusal of `promotion`, and `VOUCHER_REFUSAL_WRONG_SLOT` for the second, and `CreateOrder` fails `FAILED_PRECONDITION` with the text of the refusal, for example `voucher rejected: expired`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutRefusedVoucherGivesNoDiscount_MultishopCheckout`, `contexts/ordering/order/internal/order/route_voucher_edges_test.go` `TestVoucherCountsOnlyInASlotOfItsScopeAndShop`, `contexts/ordering/order/internal/order/redemption_test.go` `TestCreateOrders_InvalidVoucher_RejectedAndStockReleased`

## MODIFIED Requirements

### Requirement: OrderService exposes a read-only checkout quote

`OrderService` in `platform/order/v1/order.proto` SHALL gain `PreviewCheckout(PreviewCheckoutRequest) returns (PreviewCheckoutResponse)` with messages `ShopVoucher {seller_id=1, code=2}`, `PreviewCheckoutRequest {address_id=1, item_ids=2 (repeated), shop_vouchers=3 (repeated ShopVoucher), platform_voucher_code=4}`, `CheckoutGroupQuote {seller_id=1, item_ids=2 (repeated), items_subtotal=3, shipping_fee=4, is_free_shipping=5, shop_voucher_code=6, shop_discount_amount=7, platform_discount_amount=8, total_amount=9, estimated_delivery_at=10 (Timestamp)}`, `VoucherQuote {code=1, scope=2 (CheckoutVoucherScope), seller_id=3, valid=4, reason=5 (deprecated, never set), discount_amount=6, refusal=7 (platform.promotion.v1.VoucherRefusal)}` (where `CheckoutVoucherScope` is a local enum in `order.proto`: `CHECKOUT_VOUCHER_SCOPE_UNSPECIFIED = 0`, `CHECKOUT_VOUCHER_SCOPE_SHOP = 1`, `CHECKOUT_VOUCHER_SCOPE_PLATFORM = 2`, the same numbers as `platform.promotion.v1.VoucherScope`; `order.proto` SHALL NOT import `promotion.proto`; it imports `voucher_refusal.proto`, which holds only `VoucherRefusal`) and `PreviewCheckoutResponse {groups=1 (repeated), vouchers=2 (repeated), items_subtotal=3, shipping_fee=4, discount_amount=5, total_amount=6, shipping_quoted=7 (bool), shipping_address=8 (platform.identity.v1.Address)}`; every amount is `int64`. The RPC comment SHALL state that it reserves nothing, that a rejected voucher is reported in `vouchers[]` and not raised, that `FAILED_PRECONDITION` ("cart is empty") is returned when `item_ids` match no cart line, that it acts only for the authenticated buyer's own cart and addresses, and that its figures are those `CreateOrder` places for the same request. Existing RPCs and messages SHALL NOT change.

#### Scenario: Checkout contract: PreviewCheckout exists on OrderService
- **WHEN** the compiled `OrderService` descriptor is inspected
- **THEN** it lists every existing RPC unchanged plus `PreviewCheckout` with input `PreviewCheckoutRequest` and output `PreviewCheckoutResponse`
- **VERIFIED BY**: Go descriptor test `contracts/platform/order/v1/checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Quote messages have fixed names, numbers and types
- **WHEN** the descriptor test reads `ShopVoucher`, `PreviewCheckoutRequest`, `CheckoutGroupQuote`, `VoucherQuote` and `PreviewCheckoutResponse`
- **THEN** every field name, number, type and repeated label equals the list above, `VoucherQuote.scope` is the local `platform.order.v1.CheckoutVoucherScope` with values UNSPECIFIED=0, SHOP=1, PLATFORM=2 (names and numbers matching `platform.promotion.v1.VoucherScope`), `order.proto` imports no `promotion.proto`, and no other field exists
- **VERIFIED BY**: Go descriptor test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Quote semantics are documented
- **WHEN** a reader opens the comments of `PreviewCheckout` and of the quote messages
- **THEN** they state: reserves nothing; rejected voucher reported not raised; `FAILED_PRECONDITION` "cart is empty" when `item_ids` match no cart line; groups sorted by `seller_id`, one per order `CreateOrder` places; `total_amount = items_subtotal + shipping_fee - shop_discount_amount - platform_discount_amount`, clamped at 0; free shipping decided per group; `estimated_delivery_at` unset when `shipping_quoted` is false; only the authenticated buyer's own cart and addresses; address fields are never logged
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Missing quote semantics are caught
- **WHEN** the test's comment helper runs against a fixture `PreviewCheckout` comment lacking "reserves nothing"
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Quote messages round-trip
- **WHEN** a `PreviewCheckoutResponse` with two groups (seller ids `s-a`, `s-b`; `items_subtotal` 300000 each; `shipping_fee` 35000 each; `platform_discount_amount` 10000 and 20000), one `VoucherQuote{scope=CHECKOUT_VOUCHER_SCOPE_PLATFORM, valid=false, reason="min spend not met"}`, `shipping_quoted=true` and a `shipping_address` is serialised and parsed
- **THEN** every field parses back equal, including the empty `VoucherQuote.seller_id` and the nested address
- **VERIFIED BY**: Go round-trip test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Maximum amounts round-trip
- **WHEN** a `CheckoutGroupQuote` with `items_subtotal`, `shipping_fee` and `total_amount` all 9223372036854775807 is serialised and parsed
- **THEN** all three int64 values parse back unchanged (no float or narrowing)
- **VERIFIED BY**: Go round-trip test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Quote of an empty selection is documented as an error
- **WHEN** a reader checks the `PreviewCheckout` comment for the case that `item_ids` match no cart line
- **THEN** it states gRPC `FAILED_PRECONDITION` with the message "cart is empty", not an empty `groups` list
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1); enforcement is tested end to end in order-multishop-checkout

#### Scenario: Checkout contract: Quote is documented as buyer-only
- **WHEN** a reader checks the `PreviewCheckout` comment for who may call it
- **THEN** it states that only the authenticated buyer's own cart and addresses are used, that the request carries no buyer id, and that a seller or service principal is denied
- **VERIFIED BY**: comment-text assertion in `checkout_compat_test.go` (tasks 2.1); enforcement is tested end to end in order-multishop-checkout

### Requirement: Shipping quote, order and voucher response carry the new fields

`CalculateShippingFeeResponse` SHALL gain `int32 estimated_delivery_days = 4` and `google.protobuf.Timestamp estimated_delivery_at = 5` (comment: computed by the server as now + `estimated_delivery_days`); `Order` SHALL gain `string checkout_id = 25`, `string platform_voucher_code = 26` and `int64 platform_discount_amount = 27` (comments: `checkout_id` is shared by every order of one checkout and equals the saga id; `platform_discount_amount` is part of `discount_amount`; `voucher_code` stays the shop voucher); `Order` fields 1-17 SHALL be unchanged and 18-24 SHALL NOT be used by this slice (reserved for q10-order-lifecycle); `platform.promotion.v1.ValidateAndReserveResponse` SHALL gain `VoucherScope scope = 5` and `string seller_id = 6` (the shop of a SHOP voucher, empty for PLATFORM) with fields 1-4 unchanged.

#### Scenario: Checkout contract: Shipping response fields are fixed
- **WHEN** the descriptor test reads `CalculateShippingFeeResponse`
- **THEN** fields 1-3 are `shipping_fee`, `is_free_shipping`, `message` unchanged and 4-5 are `estimated_delivery_days` (int32) and `estimated_delivery_at` (`google.protobuf.Timestamp`)
- **VERIFIED BY**: Go descriptor test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Order fields are fixed and 18-24 stay free
- **WHEN** the descriptor test reads `Order`
- **THEN** fields 1-17 are unchanged, 25-27 are `checkout_id` (string), `platform_voucher_code` (string) and `platform_discount_amount` (int64), and no field number between 18 and 24 is declared by this slice
- **VERIFIED BY**: Go descriptor test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Order round-trips and old readers skip the new fields
- **WHEN** an `Order` with `discount_amount` 30000, `platform_discount_amount` 10000, `checkout_id` `chk-1` and `platform_voucher_code` `PLAT10` is serialised, parsed, and parsed again with a schema that knows only fields 1 to 17
- **THEN** the full parse returns every field equal and the old-schema parse succeeds, skipping 25 to 27 without error
- **VERIFIED BY**: Go round-trip test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Voucher response reports scope and shop
- **WHEN** the descriptor test reads `platform.promotion.v1.ValidateAndReserveResponse`
- **THEN** fields 1-4 (`valid`, `reason`, `discount_amount`, `voucher_id`) are unchanged, 5-6 are `scope` (`VoucherScope`) and `seller_id` (string), and 7 is `refusal` (`VoucherRefusal`), and a response with `scope=VOUCHER_SCOPE_SHOP, seller_id=s-a` round-trips equal, and `CheckoutVoucherScope` has the same value names (after the prefix) and numbers as `VoucherScope`
- **VERIFIED BY**: Go descriptor and round-trip test `checkout_compat_test.go` (tasks 2.1)

#### Scenario: Checkout contract: Existing order messages are untouched
- **WHEN** the descriptor test compares the other `OrderService` messages (`OrderItem`, `GetOrderRequest`, `ListBuyerOrdersRequest`, `CancelOrderRequest`, `CalculateShippingFeeRequest`, `OrderPaidEvent`) with the committed expectations
- **THEN** all field names and numbers match and none is removed or renumbered
- **VERIFIED BY**: Go descriptor test `checkout_compat_test.go` (tasks 2.1)
