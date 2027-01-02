## ADDED Requirements

### Requirement: The shipping fee answer is codes and numbers

`CalculateShippingFee` SHALL answer, also to a caller without login, the fee, the free-shipping flag, the zone (UNSPECIFIED when a province is unknown), the lowest and the highest fee and the free-shipping threshold. It SHALL NOT answer a sentence.

#### Scenario: The fee answer of each zone
- **WHEN** the fee is asked for two provinces of one province, one region and two regions, above the threshold and without a province
- **THEN** the answer has the fee, the zone, 20000, 35000 and 500000, and an empty `message`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestTheShippingFeeAnswerIsCodesAndNumbers`

### Requirement: An order carries the return window

Every order that `order` answers SHALL carry the return window of the service in seconds, and `RETURN_WINDOW_CLOSED` SHALL carry it as `window_seconds` with `ends_at` when the order is completed.

#### Scenario: An order answer names the window
- **WHEN** the buyer reads an order
- **THEN** `return_window_seconds` is the window of the service
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestAnOrderCarriesTheReturnWindow`

#### Scenario: A late claim names the window and its end
- **WHEN** the buyer claims after the window of a completed order ended
- **THEN** the claim fails with `RETURN_WINDOW_CLOSED` with `window_seconds` and `ends_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestOrderRefusalsOfALimitCarryTheNumbers`

### Requirement: A refusal of a state or a limit has its own reason and numbers

Every refusal of `order` for a state or a limit SHALL carry an ErrorInfo reason of domain `order`, one per cause, with the limit or the remaining amount as metadata where the rule has one.

#### Scenario: A limit is sent with its number
- **WHEN** a claim asks too much, has a note of 501 characters or 201 lines, or a seller searches with 101 characters
- **THEN** the refusals are `REFUND_AMOUNT_INVALID` with `amount_left`, `NOTE_TOO_LONG`, `TOO_MANY_LINES` and `QUERY_TOO_LONG` with `max`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestOrderRefusalsOfALimitCarryTheNumbers`

#### Scenario: A note of staff that is too long
- **WHEN** staff send a note above the limit with a cash claim, a COD flag, a dispute hold or a goodwill refund
- **THEN** each is refused with `NOTE_TOO_LONG` and `max`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestNotesOfStaffThatAreTooLongCarryTheLimit`

#### Scenario: A bundle without stock or in a wrong number
- **WHEN** a buyer adds more bundles than there is stock for, or 100 of them
- **THEN** the refusals are `BUNDLE_OUT_OF_STOCK` with `quantity_left` and `BUNDLE_QUANTITY_INVALID` with `min` and `max`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestBundleRefusalsCarryTheNumbers`

#### Scenario: A taken tracking code
- **WHEN** a seller ships with a tracking code that is in use
- **THEN** the refusal is `AlreadyExists` with `TRACKING_CODE_IN_USE`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/errors_test.go` `TestATakenTrackingCodeHasAReason`

#### Scenario: Two causes do not share a reason
- **WHEN** a return of a cancelled order is decided, and a checkout names a code twice or two shop vouchers for one shop
- **THEN** the reasons are `RETURN_ORDER_CANCELLED`, `VOUCHER_CODE_REPEATED` and `SHOP_VOUCHER_PER_SELLER`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/errors_test.go` `TestAReturnOfACancelledOrderHasItsOwnReason`; `contexts/ordering/order/internal/rpc/reasons_test.go` `TestCheckoutRefusalsCarryAReason`

### Requirement: A code column holds only the codes of the service

Every column of `order_db` that holds a code which only Go checks SHALL have a CHECK with the same list, added after the present rows are mapped or cleaned.

#### Scenario: The CHECK lists equal the Go lists
- **WHEN** the constraints of `order_db` are read
- **THEN** each list is the list of the Go code, and a write of another code is rejected
- **VERIFIED BY**: `contexts/ordering/order/internal/store/code_checks_test.go` `TestTheCheckListsAreTheGoLists`
