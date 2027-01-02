## ADDED Requirements

### Requirement: A goodwill refund names why it is paid

`CreateGoodwillRefund` SHALL take a `GoodwillReason` other than UNSPECIFIED, keep it with the undo and answer it to staff; the note is optional, required for OTHER, and at most 500 characters.

#### Scenario: A goodwill refund without a reason
- **WHEN** staff refund without a reason, or with OTHER and no note
- **THEN** the call is refused and nothing is refunded
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_reason_test.go` `TestAGoodwillRefundNeedsAReason`
