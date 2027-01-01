## MODIFIED Requirements

### Requirement: The money of an order is compared undo by undo

`payment` SHALL compare the orders, undos and payments that changed in the period, every order with an open cash debt, and every item that is still open, by the rules below. The subject of a rule about an undo is `<order>/<undo>`. A payment is settled when it is `PAID`, `PARTIALLY_REFUNDED` or `REFUNDED`. An order counts as paid online when it was paid in the system, whatever its payment method. The value of a payment is its money plus its xu. An order SHALL count as changed when it, one of its returns or one of its undos changed. The check SHALL report and SHALL NOT repair.

| Rule | Subject | Holds when |
|---|---|---|
| `order_payment` | order | an order paid online that is `PAID`, `SHIPPED` or `COMPLETED` has a settled payment with the same money and the same xu |
| `payment_order` | order | the order of a settled payment exists, was paid online and is not `PENDING`; if it is `CANCELLED` and all its undos are BOOKED, the payment is refunded in full, money and xu |
| `settlement_entry` | order | an order paid online that is not cancelled has one sale in the ledger for its seller, with the money and the xu of its payment, its platform discount, and as commission the rate kept with the sale on the goods after the shop discount |
| `cod_share` | order | an order that was not paid online and is `COMPLETED` has one `cod_sales` row with its cash, xu and voucher share and, for a sum of xu and voucher above 0, one sale in the ledger of it for the seller; no other order has either |
| `undo_booking` | undo | each undo of the order is BOOKED in `payment` with the same parts, channel and bearer, and `order` has the version of `payment`; the value before each undo is the sum of the undos before it; `payment` has no undo that the order does not name; and the refunded money and xu of a settled payment are the sums of the undos that gave them back. A cancel that only closed an open payment names no payment |
| `undo_transfer` | undo | the money of a booked undo through the provider, or its late money, is the amount of its transfer, and the state of the undo is the one of the transfer |
| `undo_batch` | undo | once the order was credited, which for a cash order is its row in `cod_sales` and not a batch, the batch of the undo has its parts and the commission that follows from the sale, and no batch exists before; an undo borne by AGORA has a compensation of what it cost the seller, or of the goods for a cash parcel that was never credited, and the cash part when its cash is done; when an undo that the seller bears ended the order, the compensations of its goodwill refunds sum to 0 |
| `cash_debt` | undo | `payment` has an open cash debt of the undo exactly when `order` says SELLER_OWES_RULED, with the money of the undo as its amount |
| `order_zero` | order | when the booked undos of a credited order take its whole value and its whole platform voucher, the entries of the seller are exactly what Agora paid him as compensation and did not take back, so 0 without one, and every other account of the order sums to 0 |
| `ledger_batch` | batch | each batch of the period has an entry, and its entries sum to 0 |
| `released_order` | order | `order` has written the release of the order exactly when `payment` has it |
| `payout_entry` | payout | a payout has its batch of its amount, and the batch that returns it exactly when it is rejected |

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

#### Scenario: Money reconciliation: A batch that does not balance is found

- **WHEN** a batch of the period has entries that do not sum to 0, and another has no entry
- **THEN** `ledger_batch` names both
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAnUnbalancedBatchIsFound`

#### Scenario: Money reconciliation: A release on one side is found

- **WHEN** an order is released in `order` only, and another in `payment` only
- **THEN** `released_order` names both
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/money_test.go` `TestAReleaseOnOneSideIsFound`

#### Scenario: Money reconciliation: A wrong cash debt is found

- **WHEN** the cash of an undo is owed by ruling and `payment` has no debt, one of another amount, or a closed one, and the cash of another undo was confirmed while its debt is open
- **THEN** `cash_debt` names each undo, and finds nothing once each is right
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/cash_debt_test.go` `TestAWrongCashDebtIsFound`

#### Scenario: Money reconciliation: An open debt is compared whatever its age

- **WHEN** a debt is open whose order, undo and payment did not change in the period, more of them than one page holds, and `order` says that the cash is done, or does not know the order or the undo
- **THEN** `cash_debt` names each of them
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/cash_debt_test.go` `TestAnOldOpenDebtIsStillCompared`
