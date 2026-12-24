## ADDED Requirements

### Requirement: Cancel and refund events carry the lines and the time of the sale

`order.proto` SHALL define, with exactly these numbers and without a change to an earlier field:
- `OrderCancelled`: `repeated OrderLineItemFact items = 9` and `Timestamp paid_at = 10`;
- `ReturnRefunded`: `repeated OrderLineItemFact items = 8`, `Timestamp paid_at = 9`, `int64 goods_amount = 10` and
  `int64 cumulative_refunded_amount = 11`.

The comments SHALL state that `OrderCancelled.paid_at` is unset when the order was never paid, that `goods_amount` is what the
buyer paid for the goods, without shipping, and that `cumulative_refunded_amount` is the sum of the refunded returns of the
order, this one included.

#### Scenario: Net order facts: The correction fields have fixed numbers
- **WHEN** the descriptor test reads `OrderCancelled` and `ReturnRefunded`
- **THEN** each message has exactly its earlier fields and the new fields with the names, numbers and types above
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_CorrectionFieldsAreFixed`, `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ReturnAndEventAdditionsAreFixed`

#### Scenario: Net order facts: The meaning of the correction fields is documented
- **WHEN** a reader opens the comments of `OrderCancelled.paid_at`, `ReturnRefunded.goods_amount` and `ReturnRefunded.cumulative_refunded_amount`
- **THEN** they contain the three statements of the requirement
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_CorrectionFieldsAreDocumented`

#### Scenario: Net order facts: An event without the correction fields still parses
- **WHEN** an `OrderCancelled` and a `ReturnRefunded` written without the new fields are parsed with the new schema
- **THEN** both parse, `items` is empty, `paid_at` is unset and the two amounts are 0
- **VERIFIED BY**: `contracts/platform/order/v1/net_facts_compat_test.go` `TestNetFacts_EventsWithoutTheCorrectionFieldsParse`
