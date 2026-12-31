## ADDED Requirements

### Requirement: The seller and staff give money back, and staff say who bears it

`CreateGoodwillRefund` SHALL be open to the seller of the order and to a principal of type user with `payment.refund`, who acts as staff on an own order too. Everybody else, a service included, SHALL get `PERMISSION_DENIED`, and a visitor `UNAUTHENTICATED`. Goods and shipping SHALL NOT be negative and their sum SHALL be above 0; the note SHALL have 1 to 200 characters after trimming. The note SHALL be kept with the undo and SHALL NOT be answered, logged, audited or sent in an event. The answer SHALL name the undo, its parts, its channel and its claim, and not the order. Staff SHALL be able to name the seller or AGORA as the bearer, and a refund without a named bearer SHALL be borne by the seller; a seller who names AGORA SHALL get `PERMISSION_DENIED`. The bearer SHALL be in the audit entry, in the undo and in its event, and SHALL NOT change what the buyer gets.

#### Scenario: Goodwill: Nobody else gives money back

- **WHEN** a visitor, the buyer, another seller, a user with `payment.view` and `order.edit`, and a service with every permission name call it for a paid order
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and nothing is undone or audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestNobodyElseGivesMoneyBack`

#### Scenario: Goodwill: A wrong request is refused before anything is read

- **WHEN** a call has no order id, a refund id of 0 or 65 characters or with a space, a negative amount, a sum of 0, an empty note, or one of 201 characters
- **THEN** each fails with `INVALID_ARGUMENT`, and no audit entry and no undo exist
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestAWrongGoodwillRequestIsRefused`

#### Scenario: Goodwill: The note stays with the undo

- **WHEN** staff refund with a note
- **THEN** the note is in `order_undos`, and it is missing in the answer, the audit entry, the outbox and the log
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestTheNoteOfAGoodwillRefundStaysWithTheUndo`

#### Scenario: Goodwill: Staff choose who bears a refund

- **WHEN** a seller names AGORA, and staff name AGORA, SELLER and nobody for equal orders, paid online and in cash
- **THEN** the seller gets `PERMISSION_DENIED` and nothing is written or audited; the refunds of staff have the same parts, the bearers AGORA, SELLER and SELLER in undo, event and audit entry
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/goodwill_test.go` `TestStaffChooseWhoBearsAGoodwillRefund`

#### Scenario: Goodwill: A repeat with another bearer is another refund

- **WHEN** an applied refund id of a refund borne by the seller is sent again with AGORA
- **THEN** the call fails with `REFUND_ID_TAKEN` and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARepeatWithAnotherBearerIsRefused`

## REMOVED Requirements

### Requirement: The seller and staff give money back, and nobody else

**Reason**: what it says changes, and some of its cases can no longer arise: "Goodwill: Agora cannot be chosen yet".

**Migration**: requirement "The seller and staff give money back, and staff say who bears it" of this capability.
