# checkout-xu-hold Specification

## Purpose
Lets a buyer pay with xu at checkout: the xu are held, split over the orders, and given back when an order ends unpaid.

## Requirements

### Requirement: Promotion holds xu for the orders of a checkout

`XuService.HoldXu` SHALL take the shares of a checkout from the live lots of the user, the earliest `expires_at` first, and SHALL write one hold and one `SPEND` entry per order in one transaction. A share of 0 SHALL write nothing. With fewer live xu than the sum of the shares it SHALL fail with `FAILED_PRECONDITION` and the reason `XU_SHORT` and change nothing. A repeated `checkout_id` with the same user and shares SHALL answer without taking xu again; with other shares it SHALL be refused. `GetXuBalance`, `HoldXu`, `BindXu` and `ReleaseXu` SHALL accept only a service principal with `promotion.reserve` and SHALL NOT be routed at the gateway.

#### Scenario: XUH-1 Parallel checkouts cannot spend the same xu
- **WHEN** 10 checkouts of 1000 xu each run at the same time on a balance of 1000 xu, and the one that won is repeated
- **THEN** one hold of 1000 xu exists, nine calls answer `XU_SHORT`, the balance is 0 and the repeat takes nothing
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestParallelXuHoldsNeverSpendTwice`

#### Scenario: XUH-2 The oldest xu leave first
- **WHEN** a user with lots of 300 xu that expire in May and 500 xu that expire in June holds 100 xu and 250 xu for two orders
- **THEN** the May lot is empty, the June lot has 450 xu left, and each order has its own hold and `SPEND` entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestAnXuHoldTakesTheOldestLotsFirst`

#### Scenario: XUH-3 Only a service may hold xu
- **WHEN** a visitor, a buyer, a buyer whose token names `promotion.reserve` and an admin call the four calls
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and the gateway answers 404 or 501 without a call to `promotion`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestXuHoldCallsAreServiceOnly`, `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

#### Scenario: XUH-4 Other shares under a known checkout are refused
- **WHEN** a checkout that holds 100 xu for an order asks again with 200 xu, and a request has a negative share or the same order twice
- **THEN** the first is refused as `ALREADY_EXISTS`, the others as `INVALID_ARGUMENT`, and the hold keeps 100 xu
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestHoldXuRefusesOtherSharesAndBadInput`

### Requirement: A hold ends once

A hold SHALL be `HELD` for 15 minutes. `BindXu` SHALL move all holds of a checkout to `BOUND` only when each is `BOUND` or `HELD` and not expired; otherwise it SHALL fail with `FAILED_PRECONDITION` and the reason `XU_HOLD_ENDED`. A `BOUND` hold SHALL NOT end by time. A sweep each minute SHALL return expired `HELD` holds. `ReleaseXu` SHALL return what is not returned yet for a checkout or for one order and close the hold; a repeat and an unknown id SHALL answer success with 0 xu. All these calls SHALL lock the account, the hold and the lots in this order.

#### Scenario: XUH-5 Bind and sweep have one winner
- **WHEN** a bind and the sweep meet at the deadline of a hold, 50 times
- **THEN** each time either the hold is bound and the xu are gone, or the bind fails and the balance is whole
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestBindAgainstTheHoldSweepHasOneWinner`

#### Scenario: XUH-6 Hold, release, sweep and expiry of one user run together
- **WHEN** holds, binds, releases, check-ins and both sweeps of one user run in parallel and every hold is released at the end
- **THEN** no call fails with a deadlock, the entries equal the remaining xu and the balance is whole
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestXuHoldsReleasesAndSweepsOfOneUserDoNotDeadlock`

#### Scenario: XUH-7 A repeated release returns nothing more
- **WHEN** a checkout with two orders releases one order twice, then the checkout, then an unknown id
- **THEN** the calls return the share of the first order, 0, the share of the second order and 0
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestAnXuReleaseReturnsEachShareOnce`

### Requirement: Returned xu keep their date, and expired ones come back once for 30 days

A return SHALL fill the lots of the hold, the latest `expires_at` first, and SHALL never add to a lot whose `expires_at` has passed. Xu of a lot that has expired SHALL come back in one new `RETURN` lot per return that ends at 23:59:59 in Vietnam 30 days later. Xu of a `RETURN` lot that has expired SHALL NOT be renewed: the history SHALL show the return and the expiry. After each return the sum of the entries SHALL equal the sum of the remaining xu of all lots.

#### Scenario: XUH-8 A return meets live and expired lots
- **WHEN** a hold is released while its lot is live, expired and swept, expired and not swept, or an expired `RETURN` lot
- **THEN** the xu return with the old date, come back with 30 days twice, or show a return and an expiry with a balance of 0
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_hold_pg_test.go` `TestReturnedXuFollowTheExpiryOfTheirLot`

### Requirement: Xu are split over the orders of a checkout to the last one

With `xu_amount` X and orders that still cost p1..pn after vouchers and shipping fee, each order SHALL take `floor(X * p / sum(p))` xu, and the rest SHALL go one by one to the largest fractions, ties by seller id. No share SHALL exceed its order. `total_amount` SHALL be items + shipping fee - discount - xu, the money the buyer still pays.

#### Scenario: XUH-9 The split is exact for every checkout
- **WHEN** any X from 0 to the total is split over 1 to 20 orders of up to 10,000,000,000,000 dong
- **THEN** the shares sum to X, none exceeds its order, and X equal to the total leaves 0 for every order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_split_test.go` `TestXuSplitIsExactAndNeverExceedsAnOrder`

#### Scenario: XUH-10 Three shops share 10001 xu and only the cancelled one gives back
- **WHEN** 10001 xu are used on orders of 33333, 33333 and 33334 dong, one order is cancelled unpaid and the others are cancelled later
- **THEN** the shares sum to 10001, the first cancel returns only its share, and the balance is whole at the end

### Requirement: The checkout takes xu before the orders exist and gives them back after a failure

`CreateOrder` SHALL hold the xu after the quote and bind them after the vouchers. `order_sagas.xu_held` SHALL be set before `HoldXu` is called. A checkout that placed no order SHALL release the xu by its checkout id; when that fails, the saga SHALL stay `PENDING` and the sweep SHALL repeat it, and a sweep tick SHALL stop calling `promotion` after the first answer that it is down. An unknown placement result SHALL release nothing. A checkout without `xu_amount` SHALL make no xu call.

#### Scenario: XUH-11 A failure after any step gives the xu back
- **WHEN** a checkout with xu fails at the hold, at the bind or at the placement, or its answer to the hold is lost
- **THEN** no order exists, the balance is whole and the saga holds nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestAFailedCheckoutGivesItsXuBack`

#### Scenario: XUH-12 An unknown placement keeps the xu
- **WHEN** the placement fails and the orders cannot be looked up
- **THEN** `ReleaseXu` is not called and the saga stays `PENDING` with `xu_held`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestAnUnknownPlacementReleasesNoXu`

#### Scenario: XUH-13 A release that promotion misses waits for the sweep
- **WHEN** `promotion` is down while the xu of failed checkouts are released, and answers again later
- **THEN** the sagas stay `PENDING`, a sweep tick makes one call while it is down, and the next tick settles them
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestTheStaleSagaSweepReturnsXu`

### Requirement: The buyer pays the amount that was shown

An `xu_amount` above the live balance SHALL fail with `XU_SHORT`. An `xu_amount` above what the orders cost, a total that differs from `expected_total_amount`, and a hold that ended before the bind SHALL fail with `XU_AMOUNT_CHANGED`. All are `FAILED_PRECONDITION` and leave nothing held. A negative amount SHALL be `INVALID_ARGUMENT`. A repeated idempotency key SHALL return the first orders.

#### Scenario: XUH-14 Amounts that do not fit are refused
- **WHEN** a buyer asks for more xu than the balance, more xu than the total, another expected total, or -1 xu
- **THEN** the answers are `XU_SHORT`, `XU_AMOUNT_CHANGED`, `XU_AMOUNT_CHANGED` and `INVALID_ARGUMENT`, and stock and xu are not held
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestXuAmountsThatDoNotFitAreRefused`, `contexts/ordering/order/internal/rpc/xu_test.go` `TestXuRefusalsCarryTheirReason`

#### Scenario: XUH-15 A repeated key places nothing twice
- **WHEN** a checkout with xu is sent twice with one idempotency key
- **THEN** both answers name the same orders and the xu are taken once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestARepeatedCheckoutTakesXuOnce`

### Requirement: The preview shows xu and holds none

`PreviewCheckout` SHALL answer `xu_available`, `xu_balance` and `xu_usable`, the smaller of the balance and what the orders cost, and SHALL price the groups with the smaller of `xu_amount` and `xu_usable`. It SHALL hold nothing. When `promotion` does not answer within 1 s, it SHALL quote without xu and set `xu_available` to false.

#### Scenario: XUH-18 The preview works without promotion
- **WHEN** a buyer with 5000 xu previews an order of 22000 dong with 9000 xu, and again while the balance cannot be read
- **THEN** the first shows 5000 usable xu and 17000 dong, the second 22000 dong with `xu_available` false, and nothing is held
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_checkout_test.go` `TestThePreviewShowsXuAndHoldsNone`

### Requirement: The contract names the xu of an order

`Order`, `OrderPlaced` and `CheckoutGroupQuote` SHALL carry `xu_amount`. The contract SHALL say that `total_amount` is the money still to pay and that the value of an order is `total_amount + xu_amount`.

#### Scenario: XUH-19 The stored order and its event carry the xu
- **WHEN** an order with 400 xu is placed and read back
- **THEN** the order and its `OrderPlaced` have `xu_amount` 400, and items + fee - discount - xu equals `total_amount`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_cancel_pg_test.go` `TestAPlacedOrderCarriesItsXu`, `contracts/platform/order/v1/xu_contract_test.go` `TestTheOrderContractNamesXu`

### Requirement: An order that is cancelled owes its xu back

The write that cancels an order with xu SHALL mark the xu of its undo as owed (`xu-refunds`), whether the order was paid or not. A single cancel SHALL call `ReturnXu` for the order within the 2 s that it also has for stock and voucher. The cancel of the orders of a banned seller SHALL leave it to the sweep. The sweep SHALL repeat until the return is done. `ReleaseXu` SHALL be used only for a checkout that placed no order.

#### Scenario: XUH-16 Every unpaid ending returns the xu of its order
- **WHEN** an unpaid order with xu is cancelled by its buyer, by the payment deadline, by an admin or because its seller is banned, and a cash-on-delivery order is cancelled
- **THEN** the order returns its xu once, the other order of the checkout keeps its xu, and nothing is owed after the sweep
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_cancel_pg_test.go` `TestEveryUnpaidEndingReturnsTheXuOfItsOrder`

#### Scenario: XUH-17 A cancel owes only the xu that are left
- **WHEN** a paid order with xu of which a goodwill refund gave some back, and an unpaid order without xu, are cancelled
- **THEN** the first returns the rest of its xu under `cancel:<order_id>`, the second makes no call, and `ReleaseXu` is not called
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_cancel_pg_test.go` `TestACancelOwesOnlyTheXuThatAreLeft`
