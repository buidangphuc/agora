## ADDED Requirements

### Requirement: Parties and staff list the disputes of an order

`EngagementService.ListOrderDisputes` SHALL require scope `engagement:read` of a party, SHALL return the disputes of `order_id` newest first to the order's buyer, the order's seller or a user with `dispute.view`, who needs no `engagement:read`, and SHALL return `PERMISSION_DENIED` to any other caller, also when the order does not exist. A non-admin check SHALL use the order's parties from `order` and SHALL fail closed. The answer to the seller SHALL have `evidence_urls` and `resolution` empty in every dispute, and `reason_code` and `reason` as the buyer sent them, unless he holds `dispute.view`.

#### Scenario: Dispute escalation: Buyer and seller list the order's disputes newest first
- **WHEN** the buyer, then the seller, of an order with 2 disputes call ListOrderDisputes
- **THEN** each response holds the 2 disputes with the newer first
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesPartiesNewestFirst`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestListDisputesByOrderNewestFirst`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestListOrderDisputesPartiesNewestFirst`

#### Scenario: Dispute escalation: The list gives the seller no pictures or staff note
- **WHEN** the buyer, the seller, and the seller with `dispute.view` call ListOrderDisputes for an order whose 2 disputes have a reason, a link and a resolution
- **THEN** the first and the last read all three of each dispute, and the seller without the permission reads both disputes with the reason and with the links and the resolution empty
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestTheSellerReadsTheReasonButNoPicturesOrStaffNote`

#### Scenario: Dispute escalation: Admin lists any order's disputes
- **WHEN** a member with `dispute.view` calls ListOrderDisputes for an order they are not a party of while `order` is down
- **THEN** the response holds the order's disputes and `order` receives 0 calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesAdminNoUpstream`

#### Scenario: Dispute escalation: Non-party is denied
- **WHEN** a signed-in user who is neither buyer nor seller of the order calls ListOrderDisputes
- **THEN** the call returns `PERMISSION_DENIED` and no dispute is returned
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesNonPartyDenied`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestListOrderDisputesNonPartyDenied`

#### Scenario: Dispute escalation: Unknown order gives the same answer as a foreign order
- **WHEN** a non-admin calls ListOrderDisputes with an order id `order` does not know
- **THEN** the call returns `PERMISSION_DENIED`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesUnknownOrderDenied`

#### Scenario: Dispute escalation: Order without disputes lists empty
- **WHEN** the buyer calls ListOrderDisputes for their order that has no dispute
- **THEN** the response holds 0 disputes and the status is OK
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesEmpty`

#### Scenario: Dispute escalation: List needs an order id and a login
- **WHEN** a signed-in user calls ListOrderDisputes with an empty order_id, and an anonymous caller calls it with an order id
- **THEN** the first call returns `INVALID_ARGUMENT` and the second returns `UNAUTHENTICATED`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesValidationAndAnonymous`

#### Scenario: Dispute escalation: List without engagement read scope is denied
- **WHEN** a signed-in buyer of the order whose token lacks scope `engagement:read` calls ListOrderDisputes
- **THEN** the call returns `PERMISSION_DENIED`, no dispute is returned and `order` receives 0 calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesMissingScopeDenied`

#### Scenario: Dispute escalation: Order down blocks a non-admin list
- **WHEN** the buyer calls ListOrderDisputes while `order` is down
- **THEN** the call returns `UNAVAILABLE`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesUpstreamUnavailable`

## MODIFIED Requirements

### Requirement: Input that cannot be stored is refused before the hold

`CreateDispute` SHALL check its input before it reads or calls anything: `order_id` and `return_id` of 1 to 64 characters, a reason code, a reason of at most 1000 characters after spaces around it are cut (required with OTHER), and at most 5 picture keys. Blank keys SHALL be left out. Text that is not valid UTF-8 or holds a NUL character SHALL be refused. Each refusal SHALL be `INVALID_ARGUMENT` with a message that names the field and does not repeat what was typed. No input that passes SHALL be refused by the database.

#### Scenario: Dispute input: Each limit holds on both sides
- **WHEN** each field is sent at its limit and one step beyond it: an id of 64 and 65 characters, a reason of 1000 and 1001 characters with Vietnamese letters, 5 and 6 keys, a reason of spaces only with OTHER, an address in place of a key, no code, and a NUL character in each text
- **THEN** the first of each pair is accepted, every other is refused, and `order` receives 0 calls for each refusal
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/dispute_input_test.go` `TestTheInputOfADisputeIsCheckedAtItsLimits`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestARefusedInputHoldsNothing`

#### Scenario: Dispute input: The database takes whatever passes the check
- **WHEN** 2000 random inputs with letters of several alphabets, emoji, control characters and lengths around the limits are checked, and each that passes is stored in Postgres
- **THEN** no write fails because of its text
- **VERIFIED BY**: `contexts/community/engagement/internal/store/dispute_award_pg_test.go` `TestTheDatabaseTakesEveryTextThatPassesTheCheck`

## REMOVED Requirements

### Requirement: Parties and admins list the disputes of an order

**Reason**: the seller now reads the buyer's reason, so a scenario title of this requirement became false.

**Migration**: replaced by "Parties and staff list the disputes of an order".
