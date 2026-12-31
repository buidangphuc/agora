## MODIFIED Requirements

### Requirement: The seller of a completed cash-on-delivery order gets the platform share

`OrderCompleted` SHALL carry the `xu_amount` and the `platform_discount_amount` of the order, always in full. For an order that was not paid online and has a sum above 0 `payment` SHALL write one `COD_PLATFORM_SHARE` entry of that sum for the seller, with the order id as reference, and no payment. It SHALL ignore the completion of every other order. An event without an order or a seller, or with a negative amount, SHALL be parked.

#### Scenario: CPS-1 A redelivered completion credits the share once
- **WHEN** the completion of a cash-on-delivery order with 40000 xu and a platform voucher of 10000 is delivered twice, and one each of an order without a share and of an order paid online
- **THEN** the first seller has one entry of 50000, and the others have none and are not parked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestACompletedCodOrderCreditsItsShareOnce`

#### Scenario: CPS-2 The completion names the share
- **WHEN** a cash-on-delivery order with 40000 xu and a platform voucher of 10000 is completed after a return was decided, and an order without either is completed
- **THEN** the first event carries 40000 and 10000 in full, and the second carries 0 without a share
- **VERIFIED BY**: `contexts/ordering/order/internal/events/cod_share_test.go` `TestTheCompletionNamesTheFullShare`

### Requirement: A return of a cash-on-delivery order is valued once

The refund of a return of an order that was never paid online SHALL be split into cash, xu and voucher share once, when it is decided: by the seller or staff, by the sweep at `auto_refund_at`, or by a ruling for the buyer. The parts SHALL be those of its undo (`undo-record`). `order` SHALL write `CodPlatformShareReversed` with the xu and the voucher share of the undo in the same transaction, after `UndoDecided`, when their sum is above 0. After the decision the return SHALL NOT be rejected.

#### Scenario: CPS-6 Any split of returns closes every part
- **WHEN** an order of any cash, xu and voucher share is returned in any number of parts
- **THEN** the parts of its returns sum to the cash, the xu and the voucher share, and no single part is negative
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestAnySplitOfReturnsClosesEveryPart`

#### Scenario: CPS-7 Three ways at once value a return once
- **WHEN** the seller decides an approved return while the sweep and a ruling decide it
- **THEN** it has one undo and one `CodPlatformShareReversed`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestThreeWaysAtOnceDecideAReturnOnce`

#### Scenario: CPS-8 A reject against the sweep has one winner
- **WHEN** the seller rejects an approved return while the sweep decides it
- **THEN** the return is either rejected without an undo or decided, and a later reject of a decided return is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestARejectAgainstTheSweepHasOneWinner`

#### Scenario: CPS-9 Only returns that wait three days are swept
- **WHEN** the sweep runs over approved cash returns before and after their deadline, with and without a platform share
- **THEN** only those after their deadline are decided, and only the one with a share writes `CodPlatformShareReversed`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cod_return_xu_test.go` `TestTheSweepDecidesOnlyReturnsPastTheirDeadline`

#### Scenario: CPS-10 A ruling values the return
- **WHEN** a ruling favours the buyer of a rejected and of an approved return of a cash-on-delivery order with xu
- **THEN** both returns are decided with the cash in SELLER_OWES_RULED, and a repeated ruling changes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/events/cod_share_test.go` `TestARulingDecidesACodReturn`

### Requirement: The xu of a return go back without the seller

`order` SHALL call `ReturnXu` with the order id, the key `return:<return_id>` and the xu part when the refund of a cash return is decided, and repeat it in a sweep until it succeeds. The state of the return SHALL NOT depend on it. `ReturnXu` SHALL accept only a service principal with the scope `promotion.reserve`, return the xu once per key and never more than the order still holds, answer 0 for the hold of an erased user and `NOT_FOUND` for an unknown order.

#### Scenario: CPS-11 The xu follow when promotion is back
- **WHEN** a cash return is decided while `promotion` is down and the sweep runs twice after it is back
- **THEN** the return is `REFUND_DECIDED` at once and the xu return once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cod_return_xu_test.go` `TestTheXuOfAReturnFollowOnce`

#### Scenario: CPS-12 Only a service may return xu
- **WHEN** a user, an admin and a service without the scope call `ReturnXu`, and a service with it calls twice and for an unknown order
- **THEN** the first three are refused, the repeat returns 0 and the unknown order is `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_return_test.go` `TestOnlyAServiceReturnsXuOnce`

### Requirement: Buyer and seller read the parts of a return

`OrderReturn` of an order that was never paid online SHALL carry its cash, xu and voucher parts; before the refund is decided they SHALL be the parts it would have now. The seller SHALL read the cash to give back and the platform share that is taken back, and SHALL NOT be asked for the xu. The buyer SHALL read which xu came back. The notification that the seller reports the cash as paid SHALL name the xu.

#### Scenario: CPS-13 The parts are known before the return is valued
- **WHEN** a seller lists a pending return of 50000 of an order with 60000 dong cash and 40000 xu, after a decided one of 50000
- **THEN** it carries 30000 cash and 20000 xu without a time, and the return of an order paid online carries none
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_return_parts_test.go` `TestAReturnShowsItsPartsBeforeItIsDecided`

#### Scenario: CPS-14 The seller reads the cash to give back
- **WHEN** the seller opens an approved return with 30000 cash and 20000 xu, and one without xu
- **THEN** the first names 30000 cash and says that Agora returns 20000 xu, and the second shows no xu
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the cash the seller owes and the part that Agora returns`

#### Scenario: CPS-15 The buyer reads that the xu came back
- **WHEN** the buyer opens a decided return with 20000 xu and one that is not decided yet, and the seller reports the cash of the first as paid
- **THEN** the first says that 20000 xu are back, the second does not, and the notification names 20000 xu
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `says which xu came back`, `contexts/messaging/notification/internal/events/cod_return_text_test.go` `TestASettledReturnNamesItsXu`

#### Scenario: CPS-16 A cash-on-delivery sale and its return move the share end to end
- **WHEN** a cash-on-delivery order with 10000 xu is completed and a return of 50000 is decided and its cash reported as paid
- **THEN** the seller first has 10000 and then less by the xu of the return, and the buyer has these xu back without a word of the seller
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/cod_platform_share.feature` `CPS-16 A cash-on-delivery sale and its return move the share end to end`
