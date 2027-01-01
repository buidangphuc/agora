# return-refund-settlement Specification

## Purpose
Defines how an approved RMA return actually refunds the buyer. `order` records the return's refund as a durable
fact, and `payment` applies it once to the order's payment and the seller's ledger. A return can never take
back more than the order and the payment still allow.

## Requirements

### Requirement: The refund of a return is sent back through the provider

The refund that `payment` applies for the undo of a return SHALL go back through the provider with the applied amount, once per return whatever the number of deliveries. A failed transfer SHALL NOT undo the return.

#### Scenario: Provider refund: a return refund is sent once with the applied amount
- **WHEN** the refund of 120000 for a return of an online order is delivered twice
- **THEN** the provider receives one refund of 120000 under the id `return:<return id>`, and no second one fails or is sent
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`

### Requirement: An approved return is decided by the system after the deadline

Every write that moves a return to `APPROVED` (the seller, staff, the auto-approve pass) SHALL set
its `auto_refund_at` to the time of that write plus `RETURN_AUTO_REFUND_AFTER`, however the order was paid. Every move out of `APPROVED` SHALL clear it.

The lifecycle sweep SHALL decide the refund of every `APPROVED` return whose `auto_refund_at` is at or before now
as the system, at most 100 per run, oldest deadline first, through the same write as a seller refund. That write
commits the undo, its events and the sales reversal. The seller's balance SHALL NOT delay the refund. A return that
another caller moved first SHALL be skipped, so one return is refunded at most once. The returns of a CANCELLED order SHALL neither be approved nor refunded by a sweep, and SHALL NOT take a place in its batch.

`ListOrderUndos` SHALL give `auto_refund_at` as the deadline of a return only while it is `APPROVED`. No RPC
SHALL give a caller the system actor.

#### Scenario: Return endings: An approval stamps the refund deadline

- **WHEN** a return of an online-paid order and one of a cash-on-delivery order move to `APPROVED`
- **THEN** the `auto_refund_at` of each is the time of that approval plus `RETURN_AUTO_REFUND_AFTER`
- **AND** a move to `REFUND_DECIDED` or `REJECTED` clears it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalStampsTheAutoRefundDeadline`

#### Scenario: Return endings: A cash return left alone is decided by the system

- **WHEN** an approved return of 200000 of a cash-on-delivery order passes its `auto_refund_at` and the sweep runs
- **THEN** the return reads `REFUND_DECIDED`, its undo is in SELLER_OWES, and one `UndoDecided` with the actor SYSTEM exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundDecidesACashReturn`

#### Scenario: Return endings: An approved online return left alone is refunded by the system

- **WHEN** a return of 200000 on an online-paid order is `APPROVED`, nobody answers, its `auto_refund_at` passes and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` and its `auto_refund_at` is empty
- **AND** the outbox holds exactly one `UndoDecided` for it with the value 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestSweepLifecycleRefundsAnApprovedOnlineReturnPastItsDeadline`, `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`

#### Scenario: Return endings: An approved return inside its deadline is not refunded

- **WHEN** the sweep runs while the `auto_refund_at` of an `APPROVED` return is in the future
- **THEN** the return stays `APPROVED` and no `UndoDecided` exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBeforeDeadlineNoOp`

#### Scenario: Return endings: Concurrent sweeps and seller answers leave one ending

- **WHEN** eight sweeps, a seller refund and a seller rejection reach one `APPROVED` return past its deadline at the same time
- **THEN** exactly one of them moves the return and no sweep fails
- **AND** exactly one `UndoDecided` row exists when the return ends `REFUND_DECIDED`, and none when it ends `REJECTED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundRacesLeaveOneEnding`

#### Scenario: Return endings: The refund pass handles at most one batch per run

- **WHEN** 101 `APPROVED` returns are past their deadline and the sweep runs twice
- **THEN** the first run refunds 100 of them, oldest deadline first, and the second refunds the last one
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBatchBound`

#### Scenario: Return endings: The refund deadline is readable only while it applies

- **WHEN** the buyer and the seller list an `APPROVED` return of an online-paid order, then the same return once it is `REFUND_DECIDED`, and an `APPROVED` return of a cash-on-delivery order
- **THEN** the first and the last row have `auto_refund_at` as their deadline, the second has another stage without it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAutoRefundDateOnTheWire`

#### Scenario: Return endings: A silent seller's approved return reaches the buyer's payment

- **WHEN** a buyer returns part of a paid order, the seller approves and does nothing, and the refund deadline passes
- **THEN** within the settle window the payment lists one `RETURN` refund of the return amount
- **AND** the seller has one `REFUND_DEDUCTION` for the return and the buyer has one refund notification
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`; `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_RefundsOnceAndRedeliveryIsNoop`; `contexts/messaging/notification/internal/events/order_test.go` `TestADecidedReturnNamesWhatGoesBack`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: Return endings: Nobody can ask for the decision of the system

- **WHEN** the buyer of an approved return calls `DecideReturn` before its deadline
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`) and the return stays `APPROVED` with its `auto_refund_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`

#### Scenario: Return endings: Returns of cancelled orders do not starve the sweep

- **WHEN** 101 due PENDING and 101 due APPROVED returns of cancelled orders are older than one due return of each kind of other orders, and the sweep runs once
- **THEN** the two returns of the other orders are approved and refunded, and those of the cancelled ones are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancelled_sweep_test.go` `TestReturnsOfCancelledOrdersDoNotStarveTheSweep`

### Requirement: Deciding the refund of a return writes its undo in the same transaction

The refund of a return SHALL be decided only from `APPROVED`, as a compare-and-set on that status that moves it to `REFUND_DECIDED`, except by a ruling (`order-dispute-refund`). For an order paid online the same transaction
SHALL write the undo (`undo-record`), and `UndoDecided` and then `ReturnChanged` to `order.events` through `order`'s
outbox, keyed by the order id. `UndoDecided` SHALL carry as `asked_value` what the claim is worth at the decision before the caps (never a client-supplied
amount): of a return of goods the value of its units and, when shipping is due, all the shipping that was paid, also when another undo gave it back already, of a claim without goods its stored
`refund_amount`. It SHALL carry what goes back as `value`, and the returned lines. Both event ids SHALL be stable per return.

The refund of a return whose order was never paid online (the order has no paid time, e.g. cash on delivery) SHALL be decided in the same way
and write the same events; its cash is followed by `cash-refund-claims`. Whether the order was paid online SHALL be read under the
order row lock.

A transition that is refused or lost to a concurrent transition SHALL write no fact. Concurrent refunds of one return SHALL leave exactly one winner, the others failing with
`FAILED_PRECONDITION`. Only the order's seller, a member of staff with `return.decide`, a dispute ruled for the buyer and the lifecycle sweep, once the
refund deadline of the return has passed, SHALL be able to decide it. `order` SHALL NOT call `payment` to refund.

#### Scenario: Refunding an approved return emits one undo with the stored amount

- **WHEN** a buyer's return of 200000 on a paid order of 500000 is approved by the seller and then moved to
  `REFUND_DECIDED` by the seller through the gateway
- **THEN** the return reads `REFUND_DECIDED`
- **AND** `order.events` carries exactly one `UndoDecided` record for that return, keyed by the order id, with
  `asked_value` and `value` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestADecidedReturnWritesOneUndoDecided_Postgres`

#### Scenario: Refunding a pending return is refused and emits nothing

- **WHEN** the seller moves a `PENDING` return straight to `REFUND_DECIDED`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `PENDING`
- **AND** `order.events` carries no `UndoDecided` record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Concurrent refunds of one return emit one fact

- **WHEN** the seller sends eight concurrent `DecideReturn` calls moving one `APPROVED` return to `REFUND_DECIDED`
- **THEN** exactly one succeeds and the others fail with `FAILED_PRECONDITION`
- **AND** `order.events` carries exactly one `UndoDecided` record for that return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Refunding a return on an order never paid online leaves the cash to the seller

- **WHEN** a cash-on-delivery order handed over by its seller without an online payment has an `APPROVED` return of
  200000, and the seller refunds it through the gateway
- **THEN** the return reads `REFUND_DECIDED` and its undo is in SELLER_OWES
- **AND** `order.events` carries one `UndoDecided` with the channel SELLER_CASH for it, and `order.events.payment-settlement.dlq` has no
  record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestARefundOfACashReturnLeavesTheCashToTheSeller`

#### Scenario: The buyer cannot refund their own return

- **WHEN** the buyer of an order moves its `APPROVED` return to `REFUND_DECIDED` through the gateway
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`), the return stays `APPROVED`, and no `UndoDecided` record is
  written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The way of paying decides the channel

- **WHEN** the approved returns of an order paid online and of a cash-on-delivery order are decided through the store
- **THEN** the first undo has the channel PROVIDER, the second the channel SELLER_CASH, and each one `UndoDecided` row
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestTheWayOfPayingDecidesTheChannel`

### Requirement: payment refunds a return exactly once from its undo

On the `UndoDecided` of a return with channel PROVIDER `payment` SHALL refund the order's payment by the decided value, as one refund
with id `return:<return_id>`, source `RETURN` and reason `return_refunded`. That refund SHALL write the deduction for
the credited seller exactly as `seller-refund-deduction` requires. This SHALL hold:

- whichever of the return's refund and the order's credit is applied first;
- when `payment` was unavailable at the time of the refund;
- when the fact is redelivered or replayed (it then refunds and deducts nothing more);
- when one order has several returns, which refund cumulatively.

#### Scenario: An RMA refund refunds the buyer and deducts the seller

- **WHEN** the seller of a credited paid order of 500000 approves and refunds the buyer's return of 200000 through the
  gateway
- **THEN** within the settle window the buyer's `GetPayment` reads `PARTIALLY_REFUNDED` with a refunded amount of
  200000
- **AND** it lists one refund with source `RETURN` whose source id is the return id
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -200000, referencing `return:<return_id>`

#### Scenario: An RMA refund while payment is stopped is applied when it restarts

- **WHEN** `payment` is stopped, the seller of a credited paid order of 500000 refunds an approved return of
  200000 through the gateway, and `payment` is started again
- **THEN** the return reads `REFUND_DECIDED` as soon as the call returns
- **AND** after the restart, within the settle window, the payment reads `PARTIALLY_REFUNDED` with a refunded amount
  of 200000, and the seller has exactly one `REFUND_DEDUCTION` of -200000 for the return
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`; `contexts/payment/payment/internal/app/restart_test.go` `TestAReturnRefundedWhileTheServiceIsStoppedIsAppliedOnceAfterItStartsAgain`

#### Scenario: A redelivered undo of a return does not refund again

- **WHEN** a return's refund has been applied and its `UndoDecided` record is produced to `order.events` again,
  byte for byte
- **THEN** after a sentinel order of the same seller is credited, the payment still lists one refund for the return
  and has the same refunded amount
- **AND** the seller still has exactly one `REFUND_DEDUCTION` for the return
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_RefundsOnceAndRedeliveryIsNoop`

#### Scenario: Two returns on one order refund cumulatively

- **WHEN** a credited paid order of 500000 has two returns, of 200000 and 300000, and the seller approves and refunds
  the first and then the second
- **THEN** after the first the payment reads `PARTIALLY_REFUNDED` with 200000 refunded
- **AND** after the second it reads `REFUNDED` with 500000 refunded and two `RETURN` refunds
- **AND** the seller has two `REFUND_DEDUCTION` entries, -200000 and -300000, each referencing its return
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_TwoReturnsRefundCumulatively`

#### Scenario: A return and the undo of the rest refund the payment once in total

- **WHEN** the seller of a credited paid order of 500000 refunds an approved return of 200000, and the rest of
  the order is then undone
- **THEN** within the settle window the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** it lists exactly one `RETURN` refund and one refund of the rest, whose applied amounts sum to 500000
- **AND** the seller's `REFUND_DEDUCTION` entries for the order sum to -500000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_ThenTheRestRefundsTheRemainder`

### Requirement: A return asks for at most what the order still allows

A `CreateReturnRequest` of kind GOODS SHALL name units and no amount, and `order` SHALL compute its amount (`undo-record`). One of kind REFUND_ONLY
SHALL name an amount and no units, and `order` SHALL refuse it with `INVALID_ARGUMENT` and reason `REFUND_AMOUNT_INVALID` when the amount exceeds the order's
returnable remainder: the goods of the order that are not undone (`undo-record`) and not reserved by its returns that are
`PENDING` or `APPROVED`, whatever its reason is, and not reserved by an open hold (`dispute-holds`). The shipping fee SHALL NOT be part of it. A ruling on a rejected return SHALL give at most what is left beside the open returns and the holds that were opened before its own, and SHALL be refused when nothing is or open returns and earlier holds have all the goods that are left (`order-dispute-refund`).

- A request SHALL name a kind, a reason that fits it by `contracts/testdata/return-asks.json` and a request key; one that does not, or that
  names an amount with GOODS or units with REFUND_ONLY, SHALL fail with `INVALID_ARGUMENT`.
- A return of goods SHALL fail with `FAILED_PRECONDITION` and reason `CLAIMED_WITHOUT_GOODS` while a claim without goods of the buyer on the
  order is `PENDING`, `APPROVED` or `REFUND_DECIDED`, whatever units it names. A rejected or closed claim and a goodwill refund SHALL NOT block it, unless a dispute holds the rejected one.
- A request that would give nothing SHALL fail with `FAILED_PRECONDITION` and reason `NOTHING_TO_RETURN`, except a return of goods that vouchers
  paid wholly: it has the value 0 and is decided like every other.
- A claim without goods on an order whose goods vouchers paid SHALL therefore always fail with `NOTHING_TO_RETURN`.
- The checks SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its units and its amount for later returns, unless a dispute holds it, and again when the buyer lost the dispute.
- A held return SHALL NOT reduce a return that is already open when that one is decided.

`payment` SHALL book the undo of a return with exactly the value that `order` decided, whatever other undos of the order are booked, or refuse it with a code (`undo-booking`). It SHALL NOT cut it.

#### Scenario: A return above the order's remaining returnable amount is refused

- **WHEN** a paid order of 500000 has an open claim without goods of 300000 and the buyer requests a second one of 300000
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** a second one of 200000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: A rejected return frees its amount for a new return

- **WHEN** a paid order of 500000 has a return of all its goods that the seller rejects, and the buyer then requests the
  same return with a new request key
- **THEN** the new return is accepted as `PENDING`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: Concurrent return requests cannot exceed the order total

- **WHEN** the buyer of a paid order of 500000 sends eight concurrent claims without goods of 100000
- **THEN** exactly five are accepted and three fail with `INVALID_ARGUMENT`
- **AND** the order has five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Goodwill: A return can ask only for what a goodwill refund left

- **WHEN** 100000 of a shipped order of 500000 was given back and the buyer requests a return
- **THEN** a claim without goods of 500000 is refused, a return of all goods asks for 400000, and a ruling on a return of all goods that was rejected before the refund gives 400000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft`

#### Scenario: Return lines: A request is made once

- **WHEN** the same request with one key arrives twice, eight times at once, and once more after the return window closed and the claim was decided
- **THEN** one claim with one `ReturnChanged` exists, and every call answers it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestARequestIsMadeOnce`

#### Scenario: Return lines: A key stands for its claim

- **WHEN** a used key is sent with other units, with another reason, with the other kind and with only another note, and for another order
- **THEN** the first three fail with `ALREADY_EXISTS` and reason `REQUEST_KEY_TAKEN`, the fourth answers the stored claim, and the last makes a claim on its own order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAKeyStandsForItsClaim`

#### Scenario: Return lines: A malformed claim is refused before anything is read

- **WHEN** a request has no kind, NOT_RECEIVED with goods, CHANGED_MIND without goods, no reason, an amount beside lines, lines beside REFUND_ONLY, no line, 201 lines, a line twice, 0 units, a line of another order, no note for OTHER, a note of 501 characters, and a key that is missing or has a space
- **THEN** each fails with `INVALID_ARGUMENT` and no claim exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_lines_test.go` `TestAMalformedClaimIsRefused`

#### Scenario: Return lines: Only the buyer claims

- **WHEN** a visitor, the seller, another buyer, a member with `return.decide` and a service ask for a return with a correct line
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and no claim exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_lines_test.go` `TestOnlyTheBuyerClaims`

#### Scenario: Return lines: Goods that vouchers paid can come back

- **WHEN** a platform voucher of 100000 paid both units of an order with 30000 shipping, and the buyer returns one unit and then the other out of a change of mind
- **THEN** both are accepted with the value 0, the second undo takes the voucher of 100000 back and no shipping, and both wait for the seller's word about the stock
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestGoodsThatVouchersPaidCanComeBack`

#### Scenario: Return lines: A claim without goods blocks a return

- **WHEN** the buyer of the worked order claims 100000 without goods, and asks for a return of one unit while the claim is pending, approved and decided, and on equal orders after it was rejected, after a goodwill refund online and after one in cash
- **THEN** the first three fail with `FAILED_PRECONDITION` and reason `CLAIMED_WITHOUT_GOODS`, a second claim without goods of 297000 is accepted each time and one of 297001 is refused, and the last three returns are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAClaimWithoutGoodsBlocksAReturn`

#### Scenario: Return lines: A return and a claim without goods at once

- **WHEN** a return of one of three units and a claim of 397000 without goods arrive at the same time for the worked order, many times, and in another case the claim asks for 314604 after the return was accepted
- **THEN** one of the first two is accepted, and the other fails with `REFUND_AMOUNT_INVALID` or `CLAIMED_WITHOUT_GOODS`; in the other case both are accepted, and both decisions give 397000 goods and no shipping in either order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAReturnAndAClaimWithoutGoodsAtOnce`

#### Scenario: Return lines: A claim that finds nothing left still ends

- **WHEN** 100000 of the worked order were given back as goodwill, returns of one of three units and of the rest out of a change of mind are both approved, and the second is decided first
- **THEN** it gives 297000 goods, the first is REFUND_DECIDED with an undo of the value 0, the asked value 82396 and the state NOTHING_TO_SEND, `payment` books it without a transfer, and the order is not held open by it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAClaimThatFindsNothingStillEnds`

#### Scenario: Return lines: A fee that is gone still counts as asked

- **WHEN** vouchers paid both units of an order with 30000 shipping, a return of each unit as defective is open, the first is decided, the second is approved, Agora gives the 30000 back as goodwill, and the second is decided
- **THEN** its undo has the value 0 and the asked value 30000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAFeeThatIsGoneStillCountsAsAsked`

#### Scenario: Return lines: The goods are refunded and the fee is not

- **WHEN** the seller gave 100000 of goodwill for an order of one unit of 100000 with 30000 shipping, and the buyer returns the unit out of a change of mind, and then as defective
- **THEN** the first fails with `NOTHING_TO_RETURN` although the unit is free, and the second is accepted with 0 goods and 30000 shipping
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheGoodsAreRefundedAndTheFeeIsNot`

#### Scenario: Dispute hold: A new return cannot take what is disputed

- **GIVEN** an order of 500000 with a rejected claim without goods of 300000
- **WHEN** the buyer disputes it and then claims 200001 and 200000 without goods, and on an equal order claims 500000 without goods first and disputes after it
- **THEN** the first fails with `INVALID_ARGUMENT` and the second is accepted, and on the other order the hold is refused with `DISPUTE_NOT_ALLOWED` and the claim of 500000 can be decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestANewReturnCannotTakeWhatIsDisputed`
