## MODIFIED Requirements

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
