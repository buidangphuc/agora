## ADDED Requirements

### Requirement: A payment takes several undos up to its value

`payment` SHALL book several undos on one payment whose status is `PAID` or `PARTIALLY_REFUNDED`. After each, the payment's refunded amount SHALL grow by what was applied. Its status SHALL be
`PARTIALLY_REFUNDED` while the refunded value is below the value of the payment and `REFUNDED` once they are equal.

`payment` SHALL offer no call that decides a refund: what goes back is decided in `order` (`undo-record`, `goodwill-refunds`). The only refund that `payment` starts itself is that of money that settled after an
unpaid cancel (`unpaid-order-payment`). The refunded value SHALL never exceed the value of the payment, including under concurrent undos of any kind.

#### Scenario: Two partial refunds leave the payment partially refunded and then refunded

- **WHEN** the seller of a shipped order of 500000 gives back 200000 and then 300000 through the gateway, each with its own
  refund id
- **THEN** within the settle window the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 after the first
- **AND** `REFUNDED` with a refunded amount of 500000 after the second
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/cumulative_refunds.feature` `Two partial refunds leave the payment partially refunded and then refunded`

#### Scenario: Concurrent refunds with their own ids refund at most the payment amount

- **WHEN** eight undos of 125000 of a credited payment of 500000, each with its own key, are booked at the same time
- **THEN** the payment reads `REFUNDED` with a refunded amount of 500000, four undos are applied in full and four with 0
- **AND** the seller has exactly four `REFUND_DEDUCTION` entries of -125000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestUndosAtOnceNeverPassThePayment`

#### Scenario: Payment offers no refund call

- **WHEN** the descriptor test reads the calls of `PaymentService`, and a caller sends the path of the former `RefundPayment` to the gateway
- **THEN** no call of the service takes a refund amount, the gateway does not forward the request, and no payment is refunded
- **VERIFIED BY**: `contracts/platform/order/v1/one_decider_contract_test.go` `TestTheOldWayToRefundIsGone`

### Requirement: Each refund is identified by its undo and applied once

The key of a refund SHALL be the id of its undo, so a redelivered or repeated event maps to the same refund:

- `return:<return_id>` for a return.
- `cancel:<order_id>` for a cancellation, also for money that settled after an unpaid one.
- `rpc:<refund_id>` for a goodwill refund, with the refund id of the caller.

An event that repeats a key already applied to the same payment with the same asked value SHALL write nothing more. A key already used for a different payment or asked value SHALL be parked and write nothing.
Concurrent deliveries of one key SHALL apply the refund once.

#### Scenario: Retrying a refund with the same refund id refunds once

- **WHEN** the `UndoDecided` of a goodwill refund of 200000 of a credited order of 500000 is delivered twice, and eight times at once
- **THEN** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 and one refund
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -200000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ReplayAndConflict`

#### Scenario: Reusing a refund id for a different amount is refused

- **WHEN** a refund of 200000 with the key K was applied and an event with the key K and an asked value of 100000 arrives
- **THEN** it is parked after one attempt and the refunded amount of the payment stays 200000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAnImpossibleGoodwillRefundIsParked`

## MODIFIED Requirements

### Requirement: The payment reports what was refunded and by which refund

Every `PaymentTransaction` returned by `GetPayment` SHALL carry its cumulative `refunded_amount`
and its refunds, oldest first. Each refund SHALL carry:

- its id;
- its source (`SELLER_OR_ADMIN`, `RETURN`, `ORDER_CANCEL` or `LEGACY`);
- its source id: the refund id of a goodwill refund, the return id, the order id, or the payment id;
- the requested amount and the applied amount;
- its reason, one of the fixed words `goodwill`, `return_refunded` and `order_cancelled`;
- its creation time.

`ListLedgerEntries` SHALL carry each entry's reference: the payment id for an `ORDER_SETTLEMENT`, the refund id for a
`REFUND_DEDUCTION`, and empty for a payout.

#### Scenario: A partially refunded payment lists its refunds through the gateway

- **WHEN** the seller of a paid order of 500000 gives back 200000 with refund id R1, and 100000
  with refund id R2
- **THEN** the buyer's `GetPayment` through the gateway reads `PARTIALLY_REFUNDED` with a refunded amount of 300000
- **AND** it lists two refunds in that order, each with source `SELLER_OR_ADMIN`, source ids R1 and R2, and requested
  and applied amounts of 200000 and 100000
- **AND** each has the reason `goodwill`, and no note of a person is in the answer
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payment_refunds_test.go` `TestAPaymentListsItsRefundsWithFixedReasons`

#### Scenario: The seller's ledger entries name the refund each deduction belongs to

- **WHEN** a credited payment of 500000 has two refunds, R1 of 200000 and R2 of 100000
- **THEN** the seller's `ListLedgerEntries` shows the `ORDER_SETTLEMENT` referencing the payment id
- **AND** it shows two `REFUND_DEDUCTION` entries whose references are the two refunds' ids

## REMOVED Requirements

### Requirement: A payment can be refunded several times up to its amount

**Reason**: `payment` has no refund call; `order` refuses what is above the rest.

**Migration**: "A payment takes several undos up to its value" of this capability.

### Requirement: Each refund is identified by its refund id and applied once

**Reason**: The refund id of a caller is checked in `order` (`goodwill-refunds`); `payment` sees ids of undos.

**Migration**: "Each refund is identified by its undo and applied once" of this capability.

### Requirement: Every applied refund is announced once

**Reason**: Its two readers do not need it: `order` decides every refund itself, and it returns the xu.

**Migration**: `UndoDecided` says what was decided. The answer of `payment` comes with `UndoMoneyChanged` in step M4.
