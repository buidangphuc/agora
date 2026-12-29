## MODIFIED Requirements

### Requirement: Mock payments are fixture data behind the payment-provider adapter

`payment` SHALL read mock settings only from `MOCK_DATA`, a comma-separated list of adapter names; the only known adapter SHALL be `payment-provider`. A name not in the known list SHALL refuse startup naming `MOCK_DATA`. A non-empty `MOCK_DATA` with a strict ENV SHALL be refused by `config.Load()` before any other group is validated, and the error SHALL name `MOCK_DATA`. When `payment-provider` is active the service SHALL log once at boot that fixture data is served. With the adapter active, `ProcessMockPayment` SHALL run the same ownership checks, order lookup, status compare-and-set and same-transaction `PaymentSettled` outbox write as the real path; only the provider outcome SHALL come from the fixture. `MOCK_PAYMENTS` SHALL NOT be read.

#### Scenario: The fixture provider settles through the real path
- **WHEN** `MOCK_DATA=payment-provider` and the buyer of a PENDING order calls `ProcessMockPayment` with `simulate_success=true`
- **THEN** the transaction in Postgres reads PAID with `provider_reference` `mock-<transaction id>` and exactly 1 `payment_outbox_events` row of type `platform.payment.v1.PaymentSettled` exists for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestMockDataProviderSettlesThroughRealPath`

#### Scenario: A simulated failure sets FAILED and writes no outbox row
- **WHEN** `MOCK_DATA=payment-provider` and the buyer calls `ProcessMockPayment` with `simulate_success=false`
- **THEN** the transaction reads FAILED and 0 outbox rows exist for the order
- **VERIFIED BY**: `payment` `internal/payment` `TestMockDataProviderFailureWritesNoOutbox`

#### Scenario: Without the adapter the mock RPC is refused
- **WHEN** `MOCK_DATA` is empty and any caller calls `ProcessMockPayment`
- **THEN** the call fails with `failed_precondition` "mock payments are disabled" and the transaction is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPayment_DisabledByDefault`

#### Scenario: MOCK_PAYMENTS no longer enables anything
- **WHEN** the service starts with `MOCK_PAYMENTS=true` and `MOCK_DATA` empty
- **THEN** `ProcessMockPayment` fails with `failed_precondition`
- **VERIFIED BY**: `payment` `internal/app` `TestMockPaymentRefusedWithoutMockData`

#### Scenario: A strict environment refuses mock data before validating anything else
- **WHEN** `config.Load()` runs with `ENV=production`, `MOCK_DATA=payment-provider` and `DATABASE_URL` empty
- **THEN** the returned error names `MOCK_DATA`
- **VERIFIED BY**: `payment` `internal/config` `TestMockDataRefusedBeforeValidation`

#### Scenario: An unknown adapter refuses startup
- **WHEN** the service starts with `ENV=local` and `MOCK_DATA=payment-provider,llm`
- **THEN** startup fails with an error naming `MOCK_DATA` and the known adapter `payment-provider`
- **VERIFIED BY**: `payment` `internal/app` `TestRunRefusesUnknownMockAdapter`

#### Scenario: Active mock data is logged once
- **WHEN** the service starts with `MOCK_DATA=payment-provider`
- **THEN** the boot log holds exactly 1 warning naming adapter `payment-provider`
- **VERIFIED BY**: `payment` `internal/app` `TestActiveMockDataIsLoggedOnce`

#### Scenario: A user who is neither the buyer nor an admin cannot use the mock path
- **WHEN** `MOCK_DATA=payment-provider` and another buyer, or a member of the staff, calls `ProcessMockPayment` for a transaction they do not own
- **THEN** the call fails with `permission_denied` and the transaction is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPayment_Errors`

### Requirement: Admin refunds are audited through the SDK audit gate

`RefundPayment` by a principal that is not the order's seller but holds `payment.refund` SHALL write one audit event through `auditx.Gate` before the refund is applied: action `payment.admin_refund`, target type `payment`, target id the payment id, actor id the member's user id, metadata `order_id`, `refund_id` and `amount`, never the reason. The audit connection SHALL use the service principal `service-payment` with scope `audit.write`. When the write fails or times out after 2 s, the call SHALL return `Unavailable` with message `audit trail unavailable` and no refund row, status change or ledger entry SHALL be recorded. A seller refund SHALL NOT call the audit service.

#### Scenario: An admin refund writes one event with the SDK event shape
- **WHEN** a member with `payment.refund` refunds 200000 of a PAID payment with refund id `r-1`
- **THEN** exactly 1 `auditx.Event` is written with action `payment.admin_refund`, target `payment`/the payment id, actor the id of the member and metadata keys `order_id`, `refund_id`, `amount` only
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditMetadataKeys`

#### Scenario: The audit write precedes the refund
- **WHEN** a member with `payment.refund` refunds a PAID payment
- **THEN** the recorded call order is the audit write, then the refund
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditBeforeRefund`

#### Scenario: A failed audit write refuses the refund
- **WHEN** the audit writer returns an error during a staff refund
- **THEN** the call returns `Unavailable` with message `audit trail unavailable` and the payment still reads PAID with 0 refunds
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditErrorFailsClosed`

#### Scenario: A slow audit service is cut off
- **WHEN** the audit service does not answer within 2 s
- **THEN** the call returns `Unavailable` within 3 s and no refund is applied
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditTimeoutFailsClosed`

#### Scenario: The audit call is made as the service principal
- **WHEN** the audit writer sends an event
- **THEN** the outgoing metadata holds principal id `service-payment`, type `service` and scope `audit.write`, and holds no user principal
- **VERIFIED BY**: `payment` `internal/upstream` `TestAuditWriterUsesServicePrincipal`

#### Scenario: A seller refund is not audited and survives an audit outage
- **WHEN** the order's seller refunds a PAID payment while the audit service is down
- **THEN** the refund succeeds and 0 audit events are written
- **VERIFIED BY**: `payment` `internal/rpc` `TestSellerRefundIgnoresAuditOutage`

#### Scenario: A caller who is neither the seller nor an admin is denied without an event
- **WHEN** a buyer who is not the seller and holds no `payment.refund` calls `RefundPayment`
- **THEN** the call fails with `permission_denied` and 0 audit events are written
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentNonSellerDeniedNoAudit`

#### Scenario: An anonymous caller is rejected before any audit
- **WHEN** an anonymous principal calls `RefundPayment`
- **THEN** the call fails with `unauthenticated` and 0 audit events are written
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentAnonymousNoAudit`
