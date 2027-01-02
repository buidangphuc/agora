# money-reconciliation Specification

## Purpose
The nightly comparison of what buyers paid with orders, ledger, xu and payouts: its rules, the job, the command and the alerts. It reports and never repairs.

## Requirements

### Requirement: Only the payment service reads the money of orders

`OrderService.ListOrderMoney` SHALL answer only a service principal with scope `order.internal.read`, and SHALL carry no buyer and no address. It SHALL list every undo of an order in the order of their decision, cancels and undos without money included, with all parts, the bearer, the channel, the booking state, the version of the last answer and the state of the money, and the time of the release of the order. An answer of `payment` SHALL bring the order of its undo into the period, and the release of an order SHALL bring that order into the period, both without a change of the order.

#### Scenario: Money reconciliation: Everybody else is refused
- **WHEN** a visitor, a buyer, an admin and a service without the scope call `ListOrderMoney`
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestOnlyAServiceWithTheScopeReadsOrderMoney`

#### Scenario: Money reconciliation: Paging loses no order with an equal time
- **WHEN** five orders share one `updated_at` and are read two at a time
- **THEN** each order is returned once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestPagingLosesNoOrderWithAnEqualTime`

#### Scenario: Money reconciliation: The answer has the parts that payment compares

- **WHEN** an order with a shop discount, a platform discount, xu, a decided and an open return, a goodwill refund and a cancel is read by its id
- **THEN** it has its status, method, money, xu, seller and discounts, and its three undos with their parts and states, and nothing of the open return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestOrderMoneyHasThePartsThatPaymentCompares`

#### Scenario: Money reconciliation: A return brings its order into the period
- **WHEN** a refund is decided long after the last change of its order
- **THEN** the order is in the period of the return, once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReturnBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A bad period is refused
- **WHEN** the call has no period and no ids, both, a reversed period, more than 200 ids, or a cursor it did not give out
- **THEN** it returns `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestABadPeriodIsRefused`

#### Scenario: Money reconciliation: An answer brings its order into the period

- **WHEN** an undo is answered long after the last change of its order and of its return
- **THEN** the order is in the period of the answer, once, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAnAnswerBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A release brings its order into the period

- **WHEN** a completed order is released long after its last change
- **THEN** the order is in the period of the release, once, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReleaseBringsItsOrderIntoThePeriod`

### Requirement: A difference counts when two runs saw it

The job SHALL run once a day after 02:30 Vietnam time over the last 3 days. A difference SHALL count as open when it was seen in two runs at least 15 minutes apart; the job SHALL run again by itself when a first sighting is that old. A run SHALL close every item it no longer finds. One replica SHALL run at a time.

#### Scenario: Reconciliation job: An event that is still on its way is not reported
- **WHEN** a run finds a difference and the run 15 minutes later does not
- **THEN** the item was never open and is closed
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestALateEventIsNotReported`

#### Scenario: Reconciliation job: A difference is open after the second run and closed when it is gone
- **WHEN** two runs 15 minutes apart find a difference, a third does not, and a fourth finds it again
- **THEN** it is open after the second run, closed after the third, and not open after the fourth
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestADifferenceIsOpenAfterTheSecondRunAndClosedWhenItIsGone`

#### Scenario: Reconciliation job: The job runs once a night
- **WHEN** the job is asked every 5 minutes from 02:00 to 04:00 Vietnam time without a difference
- **THEN** it runs once, at 02:30
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestTheJobRunsOnceANight`

#### Scenario: Reconciliation job: Two replicas run one check
- **WHEN** two replicas are asked at the same moment
- **THEN** the check runs once
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestTwoReplicasRunOneCheck`

#### Scenario: Reconciliation job: A failed run changes nothing
- **WHEN** the check fails while an item is open
- **THEN** the item stays open, no success is recorded and the next call tries again
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestAFailedRunChangesNothing`

#### Scenario: Reconciliation job: The command checks any period
- **WHEN** an operator runs `reconcile -from 2026-01-05 -to 2026-01-06`
- **THEN** the check gets both Vietnamese days in full, the differences are printed, the nightly run is still due, and a wrong day or a reversed period is refused
- **VERIFIED BY**: `packages/go/pkg/reconcile/command_test.go` `TestTheCommandChecksAnyPeriod`

#### Scenario: Reconciliation job: The gauges show open items and the last success
- **WHEN** the metrics are collected with one open and one unconfirmed item
- **THEN** the gauge of open items is 1 for that rule and 0 for every other rule, and the last success is the time of the last nightly run
- **VERIFIED BY**: `packages/go/pkg/reconcile/reconcile_test.go` `TestTheGaugesShowOpenItemsAndTheLastSuccess`

#### Scenario: Reconciliation job: The alerts fire
- **WHEN** a rule has an open item, or the last success is more than 26 hours old
- **THEN** `ReconciliationOpenItems` or `ReconciliationNotRunning` fires, and neither fires otherwise
- **VERIFIED BY**: `infra/observability/tests/test_reconciliation_alert.py` `test_an_open_item_fires`, `infra/observability/tests/test_reconciliation_alert.py` `test_a_job_that_stopped_fires`, `infra/observability/tests/test_reconciliation_alert.py` `test_a_clean_job_fires_nothing`

#### Scenario: Reconciliation job: A payment whose order stayed behind is listed until the order follows
- **WHEN** a buyer paid an order online, the order falls back to `PENDING` in its database, the command runs, the order is put right, and the command runs again
- **THEN** the first run lists the order under `payment_order` and the second does not
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAPaymentWhoseOrderStayedBehindIsFound`; `contexts/payment/payment/internal/app/reconcile_test.go` `TestReconcileRunsWithTheLoginOfTheService`; `contexts/ordering/order/internal/app/rpc_wiring_test.go` `TestRunAnswersTheMoneyOfAPendingOrderToPayment`

### Requirement: The money of an order is compared undo by undo

`payment` SHALL compare the orders, undos and payments that changed in the period, the orders of the corrections of the period, every order with an open cash debt, and every item that is still open, by the rules below. The subject of a rule about an undo is `<order>/<undo>`. A payment is settled when it is `PAID`, `PARTIALLY_REFUNDED` or `REFUNDED`. An order counts as paid online when it was paid in the system, whatever its payment method. The value of a payment is its money plus its xu. An order SHALL count as changed when it, one of its returns or one of its undos changed. The same run SHALL compare the corrections, debts and erased accounts that changed in the period. Each subject of a rule SHALL have one difference that holds all its faults, and no text or subject SHALL name a person. A text about a payout SHALL name each part that is wrong and not the status of the payout. A difference that a correction settled SHALL be left out while its two texts stay the same, except under `order_zero`, which is judged by the amount. A difference of which earlier corrections of its lines left nothing SHALL be stored as settled by the run that first finds it, and left out. For each difference of a rule that a wallet can be corrected for the run SHALL store what the wallet of the seller lacks (`wallet-corrections`). The check SHALL report and SHALL NOT repair.

| Rule | Subject | Holds when |
|---|---|---|
| `order_payment` | order | an order paid online that is `PAID`, `SHIPPED` or `COMPLETED` has a settled payment with the same money and the same xu |
| `payment_order` | order | the order of a settled payment exists, was paid online and is not `PENDING`; if it is `CANCELLED` and all its undos are BOOKED, the payment is refunded in full, money and xu |
| `settlement_entry` | order | an order paid online that is not cancelled has one sale in the ledger for its seller, with the money and the xu of its payment, its platform discount, and as commission the rate kept with the sale on the goods after the shop discount |
| `cod_share` | order | an order that was not paid online and is `COMPLETED` has one `cod_sales` row with its cash, xu and voucher share and, for a sum of xu and voucher above 0, one sale in the ledger of it for the seller; no other order has either |
| `undo_booking` | undo | each undo of the order is BOOKED in `payment` with the same parts, channel and bearer, and `order` has the version of `payment`; the value before each undo is the sum of the undos before it; `payment` has no undo that the order does not name; and the refunded money and xu of a settled payment are the sums of the undos that gave them back. A cancel that only closed an open payment names no payment |
| `undo_transfer` | undo | the money of a booked undo through the provider, or its late money, is the amount of its transfer, and the state of the undo is the one of the transfer |
| `undo_batch` | undo | once the order was credited, which for a cash order is its row in `cod_sales` and not a batch, the batch of the undo has its parts and the commission that follows from the sale, and no batch exists before; an undo borne by AGORA has a compensation of what it cost the seller, or of the goods for a cash parcel that was never credited, and the cash part when its cash is done; when an undo that the seller bears ended the order, the compensations of its goodwill refunds sum to 0 |
| `cash_debt` | undo | `payment` has an open cash debt of the undo exactly when `order` says SELLER_OWES_RULED, or SELLER_SAYS_PAID with `cash_ruled`, with the money of the undo as its amount |
| `order_zero` | order | when the booked undos of a credited order took all its goods, the entries of the seller are exactly the shipping that was not undone, with the part of the platform voucher that paid it, plus what Agora paid him as compensation and did not take back; so 0 without either. For a cash order only the xu and the voucher in that shipping count, because its cash was never in the wallet. COMMISSION sums to 0, and XU_COST, VOUCHER_COST and, online, BUYER_MONEY to minus what was not undone. When the order has a correction, only the wallet is compared, with the correction: the compensation is then what the booked undos say, computed from them and not from the stored one, and the entries of any other seller sum to 0 |
| `ledger_batch` | batch | each batch of the period has an entry, and its entries sum to 0 |
| `released_order` | order | `order` has written the release of the order exactly when `payment` has it |
| `payout_entry` | payout | a payout has its batch of its amount; a completed one has a transfer code; a rejected or failed one has exactly one batch that returns it, to ADJUSTMENT when it is unclaimed and to the seller otherwise; the others have none |
| `adjustment_entry` | correction | each correction has its batch with the same seller, order, kind and amount, and each batch of the kinds `adjustment`, `repayment` and `write_off` has its correction |
| `seller_debt` | debt, or without one the last batch of the seller | a seller whose entries sum below 0 has one open debt whose peak is at least that sum, and no other seller has one |
| `erased_wallet` | last batch of the seller | an erased account has no balance above 0 |

#### Scenario: Money reconciliation: Consistent books give no item

- **WHEN** orders were paid with money, with both, with xu only and with a voucher only, undone in parts before and after the credit, borne by the seller and by Agora, returned and cancelled after payment, and cash-on-delivery orders were completed, returned before and after that, cancelled and lost, a cash order without xu and voucher had a refund by Agora with its cash done and was then returned as a whole, the cash of one return is owed by ruling and that of another was confirmed after one, an unpaid order was cancelled, and another one got its money after the cancel, and the check runs
- **THEN** it finds nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestConsistentBooksGiveNoItem`

#### Scenario: Money reconciliation: An order without its money is found
- **WHEN** a paid order has no settled payment, another has a payment with another amount, and a third has one with another xu amount
- **THEN** `order_payment` names each of the three orders with both sides
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAnOrderWithoutItsMoneyIsFound`

#### Scenario: Money reconciliation: A payment whose order stayed behind is found
- **WHEN** a payment settled in the period belongs to an order that is still `PENDING`, to a cancelled order without a full refund, or to an order that does not exist, and none of these orders changed in the period
- **THEN** `payment_order` names each of them
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAPaymentWhoseOrderStayedBehindIsFound`, `TestAnOrderWithAWaitingUndoIsNotHeldToAFullRefund`

#### Scenario: Money reconciliation: A wrong settlement is found

- **WHEN** an order that was paid has no sale, one with another amount, one for another seller, or a commission that is not its rate
- **THEN** `settlement_entry` names each order
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongSettlementIsFound`

#### Scenario: Money reconciliation: A wrong payout booking is found

- **WHEN** a payout has no batch, a rejected payout has no returning batch, or a completed one has one
- **THEN** `payout_entry` names each payout
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongPayoutBookingIsFound`

#### Scenario: Money reconciliation: A wrong platform share of a cash order is found

- **WHEN** a completed cash-on-delivery order has no `cod_sales` row or a wrong share, or a cancelled one has a share
- **THEN** `cod_share` names each order
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongPlatformShareOfACashOrderIsFound`

#### Scenario: Money reconciliation: A cash order needs no payment
- **WHEN** an order with an online method was handed over and completed without a payment, and one with cash on delivery was paid online
- **THEN** the first is held to `cod_share`, the second to the rules of a paid order
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestHowAnOrderWasPaidDecidesTheRules`

#### Scenario: Money reconciliation: The check needs no more than row rights
- **WHEN** the command runs with a login that can only read and write rows
- **THEN** it stores what it found
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestTheCheckNeedsNoMoreThanRowRights`

#### Scenario: Money reconciliation: An undo that payment does not have is found

- **WHEN** a return, a goodwill refund, a cash return and an unpaid cancel of four orders have no booking, a fifth is refused, a sixth has 1 xu more in `payment` than in `order`, and a seventh was answered with a version that `order` does not have
- **THEN** `undo_booking` names the seven undos, and finds nothing once each is booked, equal and answered
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAnUndoWithoutItsBookingIsFound`, `TestAnUndoBookedAndAnsweredGivesNoItem`, `TestAnUndoUpdatedInThePeriodBringsItsOrder`

#### Scenario: Money reconciliation: A gap between the undos is found

- **WHEN** the second of three undos of an order is missing in `order`, and an undo of another order exists in `payment` only
- **THEN** `undo_booking` names the third undo of the first order and the undo of the second
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAGapBetweenTheUndosIsFound`

#### Scenario: Money reconciliation: A wrong transfer is found

- **WHEN** a booked undo has no transfer, one with another amount, or reads PAID while its transfer has failed
- **THEN** `undo_transfer` names each undo
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongTransferIsFound`

#### Scenario: Money reconciliation: A wrong batch of an undo is found

- **WHEN** an undo of a credited order has no batch, or one with 1 dong too little commission, or an undo borne by AGORA has no compensation, or a cash part before its cash is done, or, on a cash order without xu and voucher, no cash part after it
- **THEN** `undo_batch` names each undo
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongBatchOfAnUndoIsFound`

#### Scenario: Money reconciliation: A seller who does not end at zero is found

- **WHEN** an order was undone as a whole and its seller has 1 dong of it left, another one has the compensation of a lost parcel, and a third the shipping fee that was not given back
- **THEN** `order_zero` names the first order only
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestASellerWhoDoesNotEndAtZeroIsFound`

#### Scenario: Money reconciliation: The seller keeps exactly the shipping that was not undone

- **WHEN** all goods of the worked order of 397000 goods and 32000 shipping, credited with 456650, are returned without the fee; on a second one Agora had given 20000 before; a third is a completed cash order with 37000 xu and a voucher of 50000, and its return takes back 34240 xu and the whole voucher; a fourth had goods of 100000 and shipping of 30000 paid by a voucher of 130000; and on a fifth, equal to the first, the undo took 1 dong too much from the seller
- **THEN** the sellers end with 32000, 53393, 2760, 30000 and 31999, `order_zero` names the fifth only and proposes +1, and `order_zero` finds nothing after staff corrected its undo by +1 through the item of `undo_batch`
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestTheSellerKeepsTheShippingThatWasNotUndone`

#### Scenario: Money reconciliation: A batch that does not balance is found

- **WHEN** a batch of the period has entries that do not sum to 0, and another has no entry
- **THEN** `ledger_batch` names both
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAnUnbalancedBatchIsFound`

#### Scenario: Money reconciliation: A release on one side is found

- **WHEN** an order is released in `order` only, and another in `payment` only
- **THEN** `released_order` names both
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAReleaseOnOneSideIsFound`

#### Scenario: Money reconciliation: A correction without its batch is found

- **WHEN** a correction has no batch, one of another amount, or one with another order, and a batch of a repayment has no correction
- **THEN** `adjustment_entry` names each of the four
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestACorrectionWithoutItsBatchIsFound`

#### Scenario: Money reconciliation: A correction brings its old order back

- **WHEN** an order was undone as a whole 60 days ago and ended at 0, and staff correct its sale by -5000 today
- **THEN** `order_zero` names the order in the next run
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestACorrectionBringsItsOrder`

#### Scenario: Money reconciliation: A debt that does not fit the ledger is found

- **WHEN** a seller is below 0 without an open debt and sells again between two runs without getting above 0, another has an open debt with a peak below what he owes, and a third has an open debt and a balance above 0
- **THEN** `seller_debt` names the three, the first under the same batch in both runs, and finds nothing for a seller whose debt fits
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestADebtThatDoesNotFitIsFound`

#### Scenario: Money reconciliation: Money of an erased account is found

- **WHEN** an erased seller has a balance of 5000, and staff then take it out with a correction that names the batch of the item
- **THEN** `erased_wallet` names his last batch, and nothing after the correction
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestMoneyOfAnErasedAccountIsFound`

#### Scenario: Money reconciliation: No text names a seller

- **WHEN** every rule finds a difference, also a sale that was booked for another seller
- **THEN** no subject and no text holds the id of a seller, and the wrong sale reads as one of another seller
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestNoTextNamesASeller`

#### Scenario: Money reconciliation: A wrong cash debt is found

- **WHEN** the cash of an undo is owed by ruling and `payment` has no debt, one of another amount, or a closed one, and the cash of another undo was confirmed while its debt is open
- **THEN** `cash_debt` names each undo, and finds nothing once each is right
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/cash_debt_test.go` `TestAWrongCashDebtIsFound`

#### Scenario: Money reconciliation: Reported ruled cash keeps its debt
- **WHEN** `order` says SELLER_SAYS_PAID with `cash_ruled` for a cash without a debt, and SELLER_SAYS_PAID without it for a cash with an open one
- **THEN** `cash_debt` names both, and finds nothing once the first has its debt and the second is closed
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/cash_debt_test.go` `TestReportedRuledCashKeepsItsDebt`

#### Scenario: Money reconciliation: An open debt is compared whatever its age

- **WHEN** a debt is open whose order, undo and payment did not change in the period, more of them than one page holds, and `order` says that the cash is done, or does not know the order or the undo
- **THEN** `cash_debt` names each of them
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/cash_debt_test.go` `TestAnOldOpenDebtIsStillCompared`
