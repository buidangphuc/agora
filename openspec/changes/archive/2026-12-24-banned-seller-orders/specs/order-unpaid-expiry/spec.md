## MODIFIED Requirements

### Requirement: An unpaid online-pay order is reminded once before its deadline

On each lifecycle sweep tick, `order` SHALL, for every order with status Pending, a payment method other than COD, no `payment_reminder_sent_at`, and `payment_due_at - PAYMENT_REMINDER_BEFORE <= now < payment_due_at`, stamp `payment_reminder_sent_at` and write one `OrderPaymentReminder` outbox row (order_id, buyer_id, total_amount, currency, payment_due_at, as in the `OrderPaymentReminder` contract) in the same transaction, with a compare-and-set on the unstamped Pending row. It SHALL write no reminder for an order that is Paid, Cancelled, COD, already reminded, already past its deadline, or an order of a banned seller. A pass SHALL handle at most 100 orders per tick.

#### Scenario: Order expiry: Reminder is emitted two hours before the deadline
- **WHEN** a Pending MOCK_MOMO order reaches `payment_due_at - PAYMENT_REMINDER_BEFORE` (2h by default; 30s under the e2e overlay) and the next sweep tick runs
- **THEN** within one `LIFECYCLE_SWEEP_INTERVAL` and before `payment_due_at`, exactly one `OrderPaymentReminder` outbox row exists for the order with the order's `payment_due_at`, and the order's `payment_reminder_sent_at` is set
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepEmitsOnePaymentReminderInsideTheConfiguredWindow`, `contexts/ordering/order/internal/order/lifecycle_test.go` `TestReminderEmittedInsideWindow`

#### Scenario: Order expiry: Reminder boundary is inclusive at deadline minus offset
- **WHEN** the sweep runs one second before `payment_due_at - PAYMENT_REMINDER_BEFORE`, and again at exactly `payment_due_at - PAYMENT_REMINDER_BEFORE`
- **THEN** the first run emits no `OrderPaymentReminder` and the second emits one
- **VERIFIED BY**: `order` `internal/order` `TestReminderBoundary`

#### Scenario: Order expiry: Repeated sweeps never repeat the reminder
- **WHEN** the sweep runs three times inside the reminder window, and two replicas run it concurrently
- **THEN** exactly one `OrderPaymentReminder` outbox row exists for the order
- **VERIFIED BY**: `order` `internal/order` `TestReminderEmittedOnce`

#### Scenario: Order expiry: A paid order is never reminded
- **WHEN** the order moved to Paid before the reminder time and the sweep runs inside the reminder window
- **THEN** no `OrderPaymentReminder` outbox row exists for the order
- **VERIFIED BY**: `order` `internal/order` `TestReminderSkipsPaidOrder`

#### Scenario: Order expiry: A COD order is never reminded
- **WHEN** the sweep runs for a Pending COD order placed more than `PAYMENT_DEADLINE - PAYMENT_REMINDER_BEFORE` ago
- **THEN** no `OrderPaymentReminder` outbox row exists for the order
- **VERIFIED BY**: `order` `internal/order` `TestReminderSkipsCodOrder`

#### Scenario: Order expiry: A sweep that first sees an order past its deadline sends no reminder
- **WHEN** the first sweep that sees a Pending online order runs after its `payment_due_at`
- **THEN** the order is cancelled by the expiry pass and no `OrderPaymentReminder` outbox row exists for it
- **VERIFIED BY**: `order` `internal/order` `TestLateFirstSweepExpiresWithoutReminder`

#### Scenario: Order expiry: A reminder pass handles at most 100 orders per tick
- **WHEN** 250 Pending online orders are inside the reminder window and one sweep tick runs
- **THEN** 100 `OrderPaymentReminder` rows are written, and two more ticks write the remaining 150
- **VERIFIED BY**: `order` `internal/store` `TestFindReminderDueBatchBound`

#### Scenario: Seller ban: The buyer is not asked to pay an order of a banned seller
- **WHEN** an unpaid online order of a banned seller is inside its reminder window
- **THEN** it is not selected for a reminder, and it is selected again after the ban is lifted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/seller_enforcement_test.go` `TestNoPaymentReminderForAnOrderOfABannedSeller`

### Requirement: Cancel stores a reason code and carries it on OrderCancelled

`CancelOrder` SHALL accept `reason_code` (`CancelReason`) and the winning compare-and-set SHALL store it in `orders.cancel_reason` and write it as `OrderCancelled.reason_code` from the claimed row. A buyer SHALL NOT send `CANCEL_REASON_PAYMENT_EXPIRED`, `CANCEL_REASON_ADMIN_FORCE_FAIL` or `CANCEL_REASON_SELLER_UNAVAILABLE`: such a request SHALL get `PERMISSION_DENIED` before any write. `ForceFailSaga` SHALL cancel with `CANCEL_REASON_ADMIN_FORCE_FAIL`. An unset `reason_code` SHALL be stored as `CANCEL_REASON_UNSPECIFIED`. `GetOrder` SHALL return `cancel_reason`. The cancel authz is unchanged: only the order's buyer may call `CancelOrder`.

#### Scenario: Order expiry: Buyer cancel stores the chosen reason
- **WHEN** the buyer calls `CancelOrder` on their Pending order with `reason_code` CANCEL_REASON_CHANGED_MIND
- **THEN** `GetOrder` returns status Cancelled and `cancel_reason` CHANGED_MIND, and the `OrderCancelled` event carries reason_code CHANGED_MIND
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresChosenReason`

#### Scenario: Order expiry: Cancel without a reason code still succeeds
- **WHEN** the buyer calls `CancelOrder` on their Pending order without `reason_code`
- **THEN** the order is Cancelled with `cancel_reason` UNSPECIFIED and the stock is released
- **VERIFIED BY**: `order` `internal/rpc` `TestCancelOrderWithoutReasonCode`

#### Scenario: Order expiry: Buyer cannot send a system reason code
- **WHEN** the buyer calls `CancelOrder` with `reason_code` PAYMENT_EXPIRED, then with ADMIN_FORCE_FAIL and with SELLER_UNAVAILABLE
- **THEN** each call fails with `PERMISSION_DENIED` and the order is still Pending
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderSystemReasonCodeDenied`

#### Scenario: Order expiry: Another user cannot cancel with a reason
- **WHEN** a user who is not the order's buyer calls `CancelOrder` with `reason_code` CHANGED_MIND
- **THEN** the call fails with `PERMISSION_DENIED` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestCancelOrderOtherUserWithReasonDenied`

#### Scenario: Order expiry: Cancel of a shipped order is refused
- **WHEN** the buyer calls `CancelOrder` with `reason_code` CHANGED_MIND on a Shipped order
- **THEN** the call fails with `FAILED_PRECONDITION`, the order is still Shipped and `cancel_reason` is UNSPECIFIED
- **VERIFIED BY**: `order` `internal/order` `TestCancelShippedOrderKeepsReasonUnset`

#### Scenario: Order expiry: Admin force-fail records its own reason
- **WHEN** an admin calls `ForceFailSaga` on a Pending order
- **THEN** the order is Cancelled with `cancel_reason` ADMIN_FORCE_FAIL and `OrderCancelled.reason_code` ADMIN_FORCE_FAIL
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaStoresAdminReason`

#### Scenario: Order expiry: Concurrent buyer cancel and expiry keep one reason
- **WHEN** the buyer's `CancelOrder` (CHANGED_MIND) and the expiry sweep race on the same expired Pending order
- **THEN** exactly one wins; the stored `cancel_reason` equals the winner's and the single `OrderCancelled` carries the same reason_code
- **VERIFIED BY**: `order` `internal/store` `TestCancelReasonMatchesClaimWinner`
