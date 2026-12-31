# money-reconciliation Specification

## Purpose
The nightly comparison of what buyers paid with orders, ledger, xu and payouts: its rules, the job, the command and the alerts. It reports and never repairs.

## Requirements

### Requirement: The money of an order is compared across order and payment

`payment` SHALL compare the orders and payments that changed in the period, and every item that is still open, by the rules below. A payment is settled when it is `PAID`, `PARTIALLY_REFUNDED` or `REFUNDED`. An order counts as paid online when it was paid in the system, whatever its payment method. The value of a payment is its money plus its xu. An order SHALL count as changed when it or one of its returns changed.

| Rule | Subject | Holds when |
|---|---|---|
| `order_payment` | order | an order paid online that is `PAID`, `SHIPPED` or `COMPLETED` has a settled payment with the same money and the same xu |
| `payment_order` | order | the order of a settled payment exists, was paid online and is not `PENDING`; if it is `CANCELLED`, the payment is refunded in full, money and xu |
| `return_refund` | order/return, or order/refund id | a return or a goodwill refund that the order lists as refunded has the row of its undo id in `payment_refunds` |
| `settlement_entry` | payment | a settled payment that is not refunded in full has one `ORDER_SETTLEMENT` of money plus xu plus the platform discount for the seller of the order, and its `COMMISSION` is the stored rate of the goods after the shop discount |
| `refund_entry` | payment | the refunds of a payment add up to its refunded money and xu; the refunded xu are the share that `undocalc.Share` gives for the refunded value; once the seller was credited, each refund has a `REFUND_DEDUCTION` of its money and an `XU_CLAWBACK` of its xu, and the `COMMISSION_REVERSAL` and `PLATFORM_VOUCHER_CLAWBACK` entries add up to what the refunds in their order give: by the goods of each undo, and all of both when the payment is refunded in full, except for a goodwill refund of an order whose vouchers paid all goods |
| `cod_share` | order, or order/return | an order that was not paid online and is `COMPLETED` has one `cod_sales` row with its cash, xu and voucher share and, for a sum of xu and voucher above 0, one `COD_PLATFORM_SHARE` of it for the seller; no other order has either; each cash return that the order lists with xu or a voucher share has its `cod_share_reversals` row and, once the share was credited, its `COD_SHARE_REVERSAL` |
| `payout_entry` | payout | a payout has one debit of its amount, and a rejected one also its reversal |

#### Scenario: Money reconciliation: Consistent books give no item
- **WHEN** orders were paid with money, with both, with xu only and with a voucher only, refunded in parts before and after the credit, returned and cancelled after payment, and cash-on-delivery orders were completed, returned before and after that and cancelled, all booked through the service, and the check runs
- **THEN** it finds nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestConsistentBooksGiveNoItem`

#### Scenario: Money reconciliation: An order without its money is found
- **WHEN** a paid order has no settled payment, another has a payment with another amount, and a third has one with another xu amount
- **THEN** `order_payment` names each of the three orders with both sides
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAnOrderWithoutItsMoneyIsFound`

#### Scenario: Money reconciliation: A payment whose order stayed behind is found
- **WHEN** a payment settled in the period belongs to an order that is still `PENDING`, to a cancelled order without a full refund, or to an order that does not exist, and none of these orders changed in the period
- **THEN** `payment_order` names each of them
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAPaymentWhoseOrderStayedBehindIsFound`

#### Scenario: Money reconciliation: A refunded return without a refund is found
- **WHEN** an order lists a refunded return and `payment_refunds` has no row for it
- **THEN** `return_refund` names the order and the return
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestARefundedReturnWithoutARefundIsFound`

#### Scenario: Money reconciliation: A wrong settlement is found
- **WHEN** a settled payment has no credit, one with another amount, one for another seller, or a commission that is not its rate
- **THEN** `settlement_entry` names each payment
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongSettlementIsFound`

#### Scenario: Money reconciliation: A wrong refund booking is found
- **WHEN** the refunds of a payment do not add up to its refunded money or xu, the parts are not the split of the refunded value, or a refund of a credited payment lacks its deduction, its xu clawback, its commission reversal or its voucher clawback
- **THEN** `refund_entry` names the payment
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongRefundBookingIsFound`

#### Scenario: Money reconciliation: A wrong payout booking is found
- **WHEN** a payout has no debit, or a rejected payout has no reversal
- **THEN** `payout_entry` names the payout
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongPayoutBookingIsFound`

#### Scenario: Money reconciliation: A wrong platform share of a cash order is found
- **WHEN** a completed cash-on-delivery order has no `cod_sales` row or a wrong share entry, a cancelled one has a share, or a valued return has no reversal row or no reversal entry
- **THEN** `cod_share` names each order or return
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAWrongPlatformShareOfACashOrderIsFound`

#### Scenario: Money reconciliation: A cash order needs no payment
- **WHEN** an order with an online method was handed over and completed without a payment, and one with cash on delivery was paid online
- **THEN** the first is held to `cod_share`, the second to the rules of a paid order
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestHowAnOrderWasPaidDecidesTheRules`

#### Scenario: Money reconciliation: The check needs no more than row rights
- **WHEN** the command runs with a login that can only read and write rows
- **THEN** it stores what it found
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestTheCheckNeedsNoMoreThanRowRights`

#### Scenario: Money reconciliation: Refunds by goods and by value are both right
- **WHEN** a payment has a goodwill refund, then two returns booked from `UndoDecided`, and one of them lacks 1 dong of its commission reversal
- **THEN** `refund_entry` names the payment, and finds nothing once the entry is right
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestRefundsByGoodsAndByValueAreBothRight`

#### Scenario: Money reconciliation: A goodwill refund without a booking is found
- **WHEN** an order lists a goodwill refund and `payment_refunds` has no row with its undo id
- **THEN** `return_refund` names the order and the refund id, and finds nothing once the row exists
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAGoodwillRefundWithoutABookingIsFound`

### Requirement: Only the payment service reads the money of orders

`OrderService.ListOrderMoney` SHALL answer only a service principal with scope `order.internal.read`, and SHALL carry no buyer and no address. It SHALL list the undos of returns and of goodwill refunds: those paid through the provider with their undo id and value, those in cash with their xu and voucher part.

#### Scenario: Money reconciliation: Everybody else is refused
- **WHEN** a visitor, a buyer, an admin and a service without the scope call `ListOrderMoney`
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestOnlyAServiceWithTheScopeReadsOrderMoney`

#### Scenario: Money reconciliation: Paging loses no order with an equal time
- **WHEN** five orders share one `updated_at` and are read two at a time
- **THEN** each order is returned once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestPagingLosesNoOrderWithAnEqualTime`

#### Scenario: Money reconciliation: The answer has the parts that payment compares
- **WHEN** an order with a shop discount, a platform discount, xu and a decided and an open return is read by its id
- **THEN** it has its status, method, money, xu, seller and discounts, and only the decided return, with the value of its undo
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestOrderMoneyHasThePartsThatPaymentCompares`

#### Scenario: Money reconciliation: A return brings its order into the period
- **WHEN** a refund is decided long after the last change of its order
- **THEN** the order is in the period of the return, once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReturnBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A bad period is refused
- **WHEN** the call has no period and no ids, both, a reversed period, more than 200 ids, or a cursor it did not give out
- **THEN** it returns `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestABadPeriodIsRefused`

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
