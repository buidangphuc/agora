## MODIFIED Requirements

### Requirement: A return takes the platform share back

`payment` SHALL store the reversal of a return, or of a goodwill refund in cash, once, from `UndoDecided` with channel SELLER_CASH, and write a `COD_SHARE_REVERSAL` entry of its xu plus its voucher share, with the return id as reference, when the share was credited; the credit SHALL write the reversals that came first. A reversal of an order that was never completed SHALL book nothing. Both entry types SHALL need a reference, the share SHALL be positive and the reversal negative. Inside the hold window the share minus its reversals SHALL be held.

#### Scenario: CPS-3 Every order of events ends with the same balance
- **WHEN** a sale with a share of 50000 is completed and two returns take 20000 and 30000 back, in every order of the three events and each twice
- **THEN** the seller has one credit, two reversals and a balance of 0
- **AND** a reversal of an order that is not completed books nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestCompletionAndReversalsCommute`

#### Scenario: CPS-4 A share is held and a reversed share is not
- **WHEN** a share of 50000 was credited while the order can still be returned and a return takes 20000 back
- **THEN** 30000 is held, and a payout of more than the rest is refused
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestAPlatformShareIsHeldUntilTheReturnsAreClosed`

#### Scenario: CPS-5 Every cash-on-delivery ending gives the seller the right share
- **WHEN** orders with cash only, with xu, and with xu and a platform voucher end by a cancel before shipping, by a completion, by a return before it, by a return after it, and by two partial returns
- **THEN** each seller has the share of what was not returned, and a cancelled order has no entry
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestEveryCodEndingGivesTheSellerTheRightShare`

### Requirement: A return of a cash-on-delivery order is valued once

The refund of a return of an order that was never paid online SHALL be split into cash, xu and voucher share once, when it is decided: by the seller or staff, by the sweep at `auto_refund_at`, or by a ruling for the buyer. The parts SHALL be those of its undo (`undo-record`). `UndoDecided` SHALL carry the xu and the voucher share, from which `payment` takes the platform share back. After the decision the return SHALL NOT be rejected.

#### Scenario: CPS-6 Any split of returns closes every part
- **WHEN** an order of any cash, xu and voucher share is returned in any number of parts
- **THEN** the parts of its returns sum to the cash, the xu and the voucher share, and no single part is negative
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestAnySplitOfReturnsClosesEveryPart`

#### Scenario: CPS-7 Three ways at once value a return once
- **WHEN** the seller decides an approved return while the sweep and a ruling decide it
- **THEN** it has one undo and one `UndoDecided`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestThreeWaysAtOnceDecideAReturnOnce`

#### Scenario: CPS-8 A reject against the sweep has one winner
- **WHEN** the seller rejects an approved return while the sweep decides it
- **THEN** the return is either rejected without an undo or decided, and a later reject of a decided return is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_return_parts_test.go` `TestARejectAgainstTheSweepHasOneWinner`

#### Scenario: CPS-9 Only returns that wait three days are swept
- **WHEN** the sweep runs over approved cash returns before and after their deadline, with and without a platform share
- **THEN** only those after their deadline are decided, and only the one with a share has xu or a voucher part in its `UndoDecided`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cod_return_xu_test.go` `TestTheSweepDecidesOnlyReturnsPastTheirDeadline`

#### Scenario: CPS-10 A ruling values the return
- **WHEN** a ruling favours the buyer of a rejected and of an approved return of a cash-on-delivery order with xu
- **THEN** both returns are decided with the cash in SELLER_OWES_RULED, and a repeated ruling changes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/events/cod_share_test.go` `TestARulingDecidesACodReturn`
