## MODIFIED Requirements

### Requirement: Return disputes, rulings and DisputeResolved

`engagement.proto` SHALL gain `enum DisputeRuling { UNSPECIFIED=0, BUYER_FAVOUR=1, SELLER_FAVOUR=2 }`; `CreateDisputeRequest.return_id = 5`; `Dispute.return_id = 11`, `Dispute.ruling = 12`, `Dispute.awarded_value = 13`, `Dispute.award_limit = 14`, `Dispute.award_fixed = 15` and `Dispute.version = 16`; `ResolveDisputeRequest.ruling = 4` and `ResolveDisputeRequest.awarded_value = 5`; `EngagementService.ListOrderDisputes` with `ListOrderDisputesRequest { order_id=1 }` and `ListOrderDisputesResponse { disputes=1 }`; `EngagementService.ListDisputes` with `ListDisputesRequest { status=1, page=2, user_id=3 }` and `ListDisputesResponse { disputes=1, page=2 }`. `events.proto` SHALL gain `DisputeResolved { dispute_id=1, order_id=2, return_id=3, status=4 (DisputeStatus), ruling=5 (DisputeRuling), resolver_id=6, resolved_at=7 (Timestamp) }`. Existing fields (`Dispute` 1-10, `CreateDisputeRequest` 1-4, `ResolveDisputeRequest` 1-3) SHALL NOT change. Comments SHALL document: `return_id` is required (INVALID_ARGUMENT without it); the claimant must be the order's buyer, and the defendant is the order's seller, whom `order` names, so that `defendant_id` is not read; `FAILED_PRECONDITION` with reason DISPUTE_NOT_ALLOWED when `order` does not allow a dispute of the return now; `ALREADY_EXISTS` with reason DISPUTE_OPEN while another dispute on the same return is OPEN or INVESTIGATING; `NOT_FOUND` for an unknown return; `UNAVAILABLE` when `order` cannot be reached, after which a repeat is safe; the `ResolveDispute` state machine (OPEN to INVESTIGATING or REJECTED; INVESTIGATING to INVESTIGATING (note update), RESOLVED or REJECTED; every other transition FAILED_PRECONDITION, in particular OPEN to RESOLVED and any move out of RESOLVED or REJECTED), that `ruling` is required for RESOLVED, that `awarded_value` is 1 to `award_limit` with BUYER_FAVOUR, exactly `award_limit` when `award_fixed`, and 0 with everything else (INVALID_ARGUMENT with reason AWARD_INVALID otherwise), and that a `ruling` sent with any status other than RESOLVED is INVALID_ARGUMENT, the existing audit action `dispute.resolve` written first, and that exactly one `DisputeChanged` is emitted per change of status; `ListOrderDisputes` readable by the order's buyer, the order's seller or staff with `dispute.view` (PERMISSION_DENIED otherwise, INVALID_ARGUMENT for an empty `order_id`), newest first; that `GetDispute` and `ListOrderDisputes` leave `reason`, `evidence_urls` and `resolution` empty for the seller, unless he holds `dispute.view`; `ListDisputes` for `dispute.view`, oldest first, UNSPECIFIED status means all, not audited. `DisputeResolved` SHALL stay in the file until nobody names it; its comment SHALL state topic `engagement.events`, key = dispute id, envelope type `platform.engagement.v1.DisputeResolved`, and that it carries ids, status and ruling only (no free text).

#### Scenario: Trust contract: Dispute RPCs exist
- **WHEN** the compiled `EngagementService` descriptor is inspected
- **THEN** `ListOrderDisputes` and `ListDisputes` exist with the types above and `CreateDispute`, `GetDispute`, `ResolveDispute` are unchanged
- **VERIFIED BY**: Go descriptor test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute fields have fixed numbers
- **WHEN** the descriptor test reads `Dispute`, `CreateDisputeRequest`, `ResolveDisputeRequest`, `DisputeRuling` and the list messages
- **THEN** `Dispute` has fields 1 to 10 unchanged plus `return_id=11`, `ruling=12`, `awarded_value=13`, `award_limit=14`, `award_fixed=15` and `version=16`; `CreateDisputeRequest` has 1 to 4 plus `return_id=5`; `ResolveDisputeRequest` has 1 to 3 plus `ruling=4` and `awarded_value=5`; the enum numbers are 0 to 2; the list messages match the list above
- **VERIFIED BY**: Go descriptor test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute with ruling round-trips
- **WHEN** a `Dispute` with `return_id`, status RESOLVED, ruling BUYER_FAVOUR and an award is serialised and parsed, and a `ResolveDisputeRequest` with ruling SELLER_FAVOUR likewise
- **THEN** every field parses back equal, and a `Dispute` serialised without fields 11 and 12 parses with empty `return_id` and ruling UNSPECIFIED
- **VERIFIED BY**: Go round-trip test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Old readers skip the dispute additions
- **WHEN** bytes of a `Dispute` with fields 11 and 12 set are parsed with a schema that knows only fields 1 to 10
- **THEN** parsing succeeds and fields 11 and 12 are skipped
- **VERIFIED BY**: Go test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: DisputeResolved message is fixed
- **WHEN** the descriptor test reads `DisputeResolved` in `events.proto` and round-trips one with status RESOLVED, ruling BUYER_FAVOUR and a `resolved_at`
- **THEN** it has exactly the seven fields above and the round-trip is lossless, and the existing event messages in the file are unchanged
- **VERIFIED BY**: Go descriptor and round-trip test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute escalation errors are documented
- **WHEN** a reader opens the `CreateDispute` comment
- **THEN** it names that `return_id` is required, FAILED_PRECONDITION with DISPUTE_NOT_ALLOWED, ALREADY_EXISTS with DISPUTE_OPEN while another dispute on the return is OPEN or INVESTIGATING, NOT_FOUND for an unknown return, UNAVAILABLE when `order` is unreachable, the claimant-is-buyer rule, and that `defendant_id` is not read
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute state machine is documented
- **WHEN** a reader opens the `ResolveDispute` comment
- **THEN** it lists the allowed transitions (including OPEN to REJECTED), states that OPEN to RESOLVED is FAILED_PRECONDITION, that `ruling` is required for RESOLVED (INVALID_ARGUMENT) and that a `ruling` with any other status is INVALID_ARGUMENT, the limits of `awarded_value`, audit `dispute.resolve` first, and one `DisputeChanged` per change of status
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute listing authz is documented
- **WHEN** a reader opens the `ListOrderDisputes` and `ListDisputes` comments
- **THEN** `ListOrderDisputes` states the order's buyer, the order's seller or staff with `dispute.view`, with PERMISSION_DENIED for others and newest first, and like `GetDispute` that the seller gets `reason`, `evidence_urls` and `resolution` empty, and `ListDisputes` states `dispute.view`, oldest first and not audited
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: DisputeResolved delivery is documented
- **WHEN** a reader opens the `DisputeResolved` comment
- **THEN** it names topic `engagement.events`, key = dispute id, the envelope type, and that it carries no free text
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Non-party callers are denied dispute reads
- **WHEN** a reader opens the `ListOrderDisputes` and `ListDisputes` comments
- **THEN** they state that a caller who is neither the order's buyer, the order's seller nor a holder of `dispute.view` gets PERMISSION_DENIED on `ListOrderDisputes` and that a caller without `dispute.view` gets PERMISSION_DENIED on `ListDisputes`
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)
