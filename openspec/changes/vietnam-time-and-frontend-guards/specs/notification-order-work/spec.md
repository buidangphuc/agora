## ADDED Requirements

### Requirement: Dates in order notifications are in Vietnam time

`team-notification` SHALL format `payment_due_at` (`HH:mm dd/MM/yyyy`) and `return_window_ends_at` (`dd/MM/yyyy`) in `Asia/Ho_Chi_Minh`, whatever the zone of the host, and SHALL embed the zone database in the binary.

#### Scenario: Order work: Payment and return deadlines are shown in Vietnam time
- **WHEN** an `OrderPaymentReminder` with `payment_due_at` 2026-01-01T18:30:00Z and an `OrderCompleted` with `return_window_ends_at` 2026-01-01T18:30:00Z are consumed
- **THEN** the reminder body contains `01:30 02/01/2026` and the completion body contains `02/01/2026`
- **VERIFIED BY**: `team-notification/internal/events/order_test.go` `TestOrderDatesAreShownInVietnamTime`
