## MODIFIED Requirements

### Requirement: An unpaid online-pay order is reminded once before its deadline

On each lifecycle sweep tick, `order` SHALL, for every order with status Pending, a payment method other than COD, a `total_amount` above 0, no `payment_reminder_sent_at`, and `payment_due_at - PAYMENT_REMINDER_BEFORE <= now < payment_due_at`, stamp `payment_reminder_sent_at` and write one `OrderPaymentReminder` outbox row (order_id, buyer_id, total_amount, currency, payment_due_at, as in the `OrderPaymentReminder` contract) in the same transaction, with a compare-and-set on the unstamped Pending row. It SHALL write no reminder for an order that is Paid, Cancelled, COD, already reminded, already past its deadline, or an order of a banned seller. A pass SHALL handle at most 100 orders per tick.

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

#### Scenario: Order expiry: An order of 0 dong is never reminded
- **WHEN** a Pending order with a total of 0 is inside the reminder window
- **THEN** no `OrderPaymentReminder` outbox row exists for it, and it expires at its deadline like any other order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/payment_reminder_test.go` `TestReminderContract_Postgres`
