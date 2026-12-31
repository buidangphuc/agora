## MODIFIED Requirements

### Requirement: ListingSalesChanged event
The order proto SHALL define `message ListingSalesChanged` with `string listing_id = 1`, `int64 sold_count = 2` and `google.protobuf.Timestamp changed_at = 3`, published on `order.events` as an `EventEnvelope` payload. `sold_count` SHALL be an absolute value, never below 0, and the comment SHALL name the topic `order.events`, the key `listing_id` and the envelope type `platform.order.v1.ListingSalesChanged`, and the message SHALL carry no personal or order identifier.

#### Scenario: Message shape is fixed
- **WHEN** the descriptor of `platform.order.v1.ListingSalesChanged` is inspected
- **THEN** it has exactly 3 fields `listing_id=1 string`, `sold_count=2 int64`, `changed_at=3 google.protobuf.Timestamp`
- **VERIFIED BY**: `contracts/platform/order/v1/discovery_compat_test.go` "TestDiscovery_ListingSalesChangedShape"

#### Scenario: No personal or order fields
- **WHEN** the fields of `ListingSalesChanged` are listed
- **THEN** none of `buyer_id`, `user_id`, `seller_id`, `order_id` or `delta` is present
- **VERIFIED BY**: `contracts/platform/order/v1/discovery_compat_test.go` "TestDiscovery_ListingSalesChangedHasNoForbiddenFields"

#### Scenario: Round trip and absolute-value documentation
- **WHEN** a `ListingSalesChanged` with `listing_id="l-1"`, `sold_count=0` and a `changed_at` is serialised and parsed, and the comment on `sold_count` is read
- **THEN** the parsed message equals the original (zero is kept as a valid absolute value) and the comment contains the text `absolute` and the text `never below 0`
- **VERIFIED BY**: `contracts/platform/order/v1/discovery_compat_test.go` "TestDiscovery_ListingSalesChangedRoundTrip"

#### Scenario: Topic, key and envelope type are documented
- **WHEN** the comment on `ListingSalesChanged` in order.proto is read
- **THEN** it contains the texts `order.events`, `key = listing_id` and `platform.order.v1.ListingSalesChanged`
- **VERIFIED BY**: `contracts/platform/order/v1/discovery_compat_test.go` "TestDiscovery_ListingSalesChangedTopicKeyTypeDocumented"

#### Scenario: Existing order messages are untouched
- **WHEN** the descriptors of `OrderPaidEvent` and `OrderCancelled` are compared with their previous field lists
- **THEN** every previous field that is not reserved keeps its name, type and number, and the check reports an error naming the message if one differs
- **VERIFIED BY**: `contracts/platform/order/v1/discovery_compat_test.go` "TestDiscovery_OrderEventsUnchanged"
