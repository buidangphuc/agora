# dispute-escalation Specification

## Purpose
Escalating a return to a dispute, its persistence and its state machine in `engagement`.

## Requirements

### Requirement: A ruling is audited first and announced once

`ResolveDispute` SHALL write the `audit` event `dispute.resolve` before it changes the dispute, with the existing metadata plus `ruling` (`buyer_favour`, `seller_favour` or empty), `awarded_value` (a decimal number with a ruling for the buyer, else empty) and `return_id`, and SHALL fail closed with `UNAVAILABLE`. The same database transaction that stores a dispute or changes its status SHALL write exactly one `DisputeChanged` to the outbox, with the ids of dispute, order and return, the new and the previous status, the ruling, the awarded value, `whole_award` (true exactly for a ruling for the buyer that awards the stored `award_limit`), the version after the change, `resolver_id` = the user id of the member from the verified Principal (empty for OPEN) and the time that the row shows as its last change. It is relayed to `engagement.events` with key = order id and the event id `dispute-changed:<dispute_id>:<version>`. The envelope SHALL have no principal for any status, so that no record names the buyer. A new note alone SHALL write none. `engagement` SHALL write no other event about a dispute.

#### Scenario: Dispute escalation: Buyer-favour ruling writes the audit event and one fact
- **WHEN** admin "adm-1" resolves INVESTIGATING dispute "d-1" (order "o-1", return "r-1", limit 429000) with status RESOLVED, ruling BUYER_FAVOUR and an award of 200000
- **THEN** exactly one `dispute.resolve` audit event is written before the update with metadata ruling "buyer_favour", awarded_value "200000" and return_id "r-1", and exactly one DisputeChanged row exists with status RESOLVED, previous status INVESTIGATING, ruling BUYER_FAVOUR, awarded value 200000, whole_award false, version 3 and resolver_id "adm-1", and its envelope has no principal
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeBuyerFavourAuditAndEvent`; `contexts/community/engagement/internal/store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`

#### Scenario: Dispute escalation: The event of a new dispute does not hold its buyer
- **WHEN** a signed-in buyer opens a dispute with a reason and a link
- **THEN** the one outbox row has the envelope type DisputeChanged, the request id and no principal, and no byte of it holds the id of the buyer, the id of the seller, the reason or the link
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestAnOpenedDisputeIsAnnouncedWithoutItsBuyer`

#### Scenario: Dispute escalation: The event tells a part from the whole
- **WHEN** staff award 200000 and 429000 of a limit of 429000, the whole of a limit that is fixed, and rule for the seller
- **THEN** `whole_award` is false, true, true and false
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestTheEventTellsAPartFromTheWhole`

#### Scenario: Dispute escalation: Rejected dispute carries no ruling
- **WHEN** an admin moves an INVESTIGATING dispute to REJECTED with no ruling
- **THEN** one DisputeChanged row is written with status REJECTED, ruling unspecified and awarded value 0
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeRejectedEventNoRuling`

#### Scenario: Dispute escalation: Seller-favour ruling is announced
- **WHEN** an admin resolves an INVESTIGATING return-linked dispute with ruling SELLER_FAVOUR
- **THEN** one DisputeChanged row is written with ruling SELLER_FAVOUR and awarded value 0
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeSellerFavourEvent`

#### Scenario: Dispute escalation: Audit is written before the update
- **WHEN** ResolveDispute runs for an INVESTIGATING dispute
- **THEN** the recorded call order is the audit write, then the status update with its outbox row
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeAuditBeforeUpdateAndEvent`

#### Scenario: Dispute escalation: Audit down blocks the ruling
- **WHEN** `audit` is down or `UPSTREAM_AUDIT_ADDR` is unset during ResolveDispute on an INVESTIGATING dispute
- **THEN** the call returns `UNAVAILABLE`, the status and the version stay and 0 DisputeChanged rows are written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_audit_test.go` `TestResolveDisputeAuditDownIsUnavailable`; `contexts/community/engagement/internal/engagement/dispute_test.go` `TestResolveDisputeAuditDownNoEvent`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`; `contexts/community/engagement/internal/rpc/disputes_audit_recovery_test.go` `TestResolveDisputeSucceedsAfterAuditRecovers`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditWriterUpstreamErrorIsReturned`

#### Scenario: Dispute escalation: A failed update leaves no event
- **WHEN** the audit write succeeds and the status update fails
- **THEN** the call returns `INTERNAL` and it wrote 0 DisputeChanged rows; a retry on a healthy store returns OK and writes exactly 1 row
- **VERIFIED BY**: `engagement` `internal/store` `TestResolveDisputeUpdateFailureWritesNoFact`

#### Scenario: Dispute escalation: A refused ruling writes no audit event and no fact
- **WHEN** a non-admin caller is denied by ResolveDispute with a ruling
- **THEN** the response is `PERMISSION_DENIED`, 0 audit events and 0 DisputeChanged rows are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeDeniedWritesNoAuditNoFact`

#### Scenario: Dispute escalation: The fact reaches Kafka once
- **WHEN** a dispute is stored and resolved with ruling BUYER_FAVOUR while the service runs against a broker
- **THEN** `engagement.events` holds exactly 2 envelopes of type `platform.engagement.v1.DisputeChanged` for it, both keyed by the order id, OPEN with version 1 before RESOLVED, and no other envelope about the dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/app/broker_test.go` `TestTheRunningServicePublishesEachFactOnceToItsTopic`; `contexts/community/engagement/internal/store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`

### Requirement: Admins list disputes by status

`EngagementService.ListDisputes` SHALL require a user with `dispute.view`, SHALL filter by `status` (unspecified = every status), SHALL return disputes oldest first by creation time with a cursor page, SHALL default the page size to 20 and clamp it to 100, and SHALL write no audit event.

#### Scenario: Dispute escalation: Admin lists open disputes oldest first
- **WHEN** a member with `dispute.view` calls ListDisputes with status OPEN while 3 OPEN and 2 RESOLVED disputes exist
- **THEN** the response holds the 3 OPEN disputes ordered by created_at ascending
- **VERIFIED BY**: `engagement` `internal/store` `TestListDisputesByStatusOldestFirst`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestListDisputesByStatusOldestFirst`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestListDisputesAdminFiltersAndOrders`

#### Scenario: Dispute escalation: Pagination boundary
- **WHEN** a member with `dispute.view` calls ListDisputes with page_size 2 over 3 disputes, then with the returned cursor
- **THEN** the first page holds 2 disputes with a next cursor and the second holds 1 dispute with no next cursor; page_size 500 returns at most 100
- **VERIFIED BY**: `engagement` `internal/store` `TestListDisputesPagination`

#### Scenario: Dispute escalation: Listing writes no audit event
- **WHEN** a member with `dispute.view` calls ListDisputes
- **THEN** 0 audit events are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListDisputesNotAudited`

#### Scenario: Dispute escalation: Non-admin and anonymous are refused
- **WHEN** a buyer, a seller and an anonymous caller each call ListDisputes
- **THEN** the buyer and the seller get `PERMISSION_DENIED` and the anonymous caller gets `UNAUTHENTICATED`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListDisputesNonAdminDenied`

### Requirement: Dispute escalation works end to end

With the q10 compose overlay (short seller answer time) and the e2e stack running `order`, `engagement`, `audit` and Kafka, a buyer SHALL be able to escalate a rejected return and an admin SHALL be able to work the dispute to a ruling through the gateway.

#### Scenario: Dispute escalation: Rejected return to resolved dispute end to end
- **WHEN** a buyer's return is rejected by the seller, the buyer escalates it, and an admin moves the dispute to INVESTIGATING and then to RESOLVED with ruling BUYER_FAVOUR and the whole `award_limit` through the gateway
- **THEN** GetDispute shows RESOLVED with ruling BUYER_FAVOUR, that award and the return_id, and QueryAuditLog for the dispute returns 2 `dispute.resolve` events, the last with metadata ruling "buyer_favour"
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_refund.feature` `Dispute refund: Ruling reaches the refund end to end`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`, `TestResolveDisputeInvestigatingIsAnnounced`, `TestResolveDisputeBuyerFavourAuditAndEvent`, `TestGetDisputeCarriesReturnAndRuling`; `contexts/community/engagement/internal/rpc/disputes_audit_test.go` `TestResolveDisputeAuditsEveryStatus`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestDisputeReturnIDAndRulingRoundTrip`

#### Scenario: Dispute escalation: Return keeps its status until the refund consumer acts
- **WHEN** a dispute is moved to INVESTIGATING
- **THEN** one DisputeChanged with status INVESTIGATING and no ruling is written, `engagement` calls `order` 0 times, and the linked return's status in `order` stays unchanged
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestResolveDisputeInvestigatingIsAnnounced`

#### Scenario: Dispute escalation: A buyer cannot rule on their own dispute end to end
- **WHEN** the buyer who opened a return-linked dispute calls ResolveDispute with ruling BUYER_FAVOUR through the gateway without the admin scope
- **THEN** the call is denied with `PERMISSION_DENIED`, the dispute stays unchanged and QueryAuditLog for the dispute returns 0 events
- **VERIFIED BY**: e2e `engagement/dispute_escalation.feature` "Dispute escalation: A buyer cannot rule on their own dispute end to end"

### Requirement: A buyer disputes a return after order held the money

`EngagementService.CreateDispute` SHALL require a `return_id`. After the scope and every check of the input, it SHALL answer `ALREADY_EXISTS` with reason DISPUTE_OPEN when the caller already has an OPEN or INVESTIGATING dispute of that return. Otherwise it SHALL choose the dispute id and ask `order` to hold the money with exactly one call, `OpenDisputeHold`, which names the return, the order, the dispute and the caller as the buyer, as the service principal `service-engagement` with the scope `order.dispute_hold`. An answer of `order` without a seller or with a limit below 1 SHALL count as no answer. It SHALL store a dispute only after `order` held the money: status `OPEN`, version 1, claimant the caller, and defendant, `award_limit` and `award_fixed` as `order` answered them. The request SHALL have no field for the defendant. At most one dispute per return SHALL be `OPEN` or `INVESTIGATING` at a time. Whether a return can be disputed SHALL be decided by `order` alone; `engagement` SHALL keep no rule about it. The call to `order` SHALL fail closed.

#### Scenario: Dispute escalation: Buyer escalates a rejected return
- **WHEN** the buyer of order "o-1" calls CreateDispute with order_id "o-1", a reason and return_id "r-1", and `order` holds the money and answers the seller, a limit of 429000 and that a part can be awarded
- **THEN** the call returns OK with a dispute in status OPEN and version 1, return_id "r-1", claimant the buyer, defendant that seller, award_limit 429000 and award_fixed false, and `order` received exactly 1 call, whose dispute id is the id of the stored dispute
- **AND** when `order` answers that only the whole can be awarded, the answer and the stored row have award_fixed true
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`; `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestTheFixedAwardOfOrderIsStored`

#### Scenario: Dispute escalation: Return that cannot be escalated is refused
- **WHEN** the buyer calls CreateDispute and `order` refuses the hold with `FAILED_PRECONDITION`
- **THEN** the call returns `FAILED_PRECONDITION` with reason DISPUTE_NOT_ALLOWED and no dispute row exists for that return
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnNotEscalatable`

#### Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
- **WHEN** the buyer calls CreateDispute for return "r-1" while an OPEN or INVESTIGATING dispute of theirs for "r-1" exists, and once when `order` answers that a confirmed hold is open
- **THEN** each call returns `ALREADY_EXISTS` with reason DISPUTE_OPEN, the number of disputes for "r-1" does not change, and `order` receives 0 calls while the dispute is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeDuplicateOpenOnReturn`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestCreateDisputeRefusedWhileOpenOrInvestigating`

#### Scenario: Dispute escalation: Concurrent creates leave one dispute
- **WHEN** 5 CreateDispute calls for the same return_id run concurrently against the database
- **THEN** exactly 1 call returns OK, the other 4 return `ALREADY_EXISTS`, and 1 dispute row and 1 DisputeChanged row exist for the return
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeUniqueOpenPerReturnConcurrent`

#### Scenario: Dispute escalation: A closed dispute leaves the decision to order
- **WHEN** the only dispute for return "r-1" is REJECTED and the buyer calls CreateDispute for "r-1", once while `order` holds the money and once while it refuses
- **THEN** the first returns OK with a new OPEN dispute, so that "r-1" has 2 dispute rows, and the second returns `FAILED_PRECONDITION` and stores none
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeAfterClosedDisputeOnReturn`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestOrderAloneDecidesWhetherAReturnIsDisputedAgain`

#### Scenario: Dispute escalation: Unknown return or return of another order
- **WHEN** the buyer calls CreateDispute with a return_id `order` does not know, or one whose order differs from the request's order_id
- **THEN** each call returns `NOT_FOUND` and no dispute is stored
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnNotFoundOrWrongOrder`

#### Scenario: Dispute escalation: Not the buyer of the order
- **WHEN** a user who is not the buyer of order "o-1" calls CreateDispute with order_id "o-1" and a return of it, also while the buyer has an open dispute of that return
- **THEN** `order` is asked with the id of that user as the buyer, each call returns `NOT_FOUND`, no dispute is stored, and the answer does not tell that a dispute exists
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnForeignOrderNoReturnRead`

#### Scenario: Dispute escalation: The seller comes from order
- **WHEN** the buyer calls CreateDispute
- **THEN** the stored defendant is the seller that `order` answered
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeTakesTheSellerFromOrder`

#### Scenario: Dispute escalation: Order unavailable fails closed
- **WHEN** the buyer calls CreateDispute while `order` is down, does not know the call, refuses the service, answers without a seller, with a limit of 0 or a negative one, or does not answer within 2 s
- **THEN** the call returns `UNAVAILABLE` and no dispute is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnUpstreamUnavailable`; `contexts/community/engagement/internal/upstream/dispute_hold_test.go` `TestOpenDisputeHoldFailsClosed`, `TestOpenDisputeHoldIsBoundedWhenOrderHangs`

#### Scenario: Dispute escalation: A dispute needs a return
- **WHEN** the buyer calls CreateDispute for their own order without a return_id
- **THEN** the call returns `INVALID_ARGUMENT`, no dispute is stored and `order` receives 0 calls
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeNeedsAReturn`

#### Scenario: Dispute escalation: Anonymous caller cannot create a dispute
- **WHEN** an anonymous caller calls CreateDispute with a return_id
- **THEN** the call returns `UNAUTHENTICATED` and `order` receives 0 calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnAnonymousDenied`

### Requirement: A dispute survives a stop at any point

The dispute row and its `DisputeChanged` with status OPEN SHALL be written in one transaction, after `order` held the money. Once the call to `order` has begun, it and the write SHALL go on also when the caller has gone or his deadline has passed, each for up to 2 seconds of its own. A caller who has gone before that call SHALL hold nothing. When the call stops at any point, a repeat by the buyer SHALL end with exactly one open dispute of the return, or with `ALREADY_EXISTS` when it is stored already. A hold for which no dispute was stored SHALL leave an ERROR line with the ids of the return and the dispute, and without the buyer and the typed text.

#### Scenario: Dispute hold: A hold without a dispute is taken over
- **GIVEN** a first CreateDispute that stopped after the hold: the answer of `order` was lost, the transaction failed on the dispute row, or it failed on the event
- **WHEN** the buyer calls CreateDispute again
- **THEN** after the first call no dispute and no event exist, and the second returns OK with one dispute and one DisputeChanged, which carry the dispute id of the second call to `order`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestAHoldWithoutADisputeIsTakenOver`

#### Scenario: Dispute hold: A lost answer does not store a second dispute
- **GIVEN** a dispute that was stored while its answer to the buyer was lost
- **WHEN** the buyer calls CreateDispute again
- **THEN** the call returns `ALREADY_EXISTS` with reason DISPUTE_OPEN, `order` receives no second call, and one dispute and one DisputeChanged exist
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestALostAnswerStoresNoSecondDispute`

#### Scenario: Dispute hold: Two tries at once store one dispute
- **WHEN** two CreateDispute calls of the buyer both get a hold from `order` before either has stored its dispute
- **THEN** one returns OK and the other `ALREADY_EXISTS`, and the only DisputeChanged names the return and the dispute that is stored, whichever of the two ids `order` heard last
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestTwoTriesAtOnceStoreOneDispute`

#### Scenario: Dispute hold: A caller who leaves does not leave a hold behind
- **WHEN** the caller cancels the call while `order` still works on the hold, and in a second case right after `order` held the money
- **THEN** `order` sees no cancel, and each time the dispute and its event are stored; a caller who cancelled before the call to `order` causes no call and no dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestACallerWhoLeavesStillGetsHisDispute`

#### Scenario: Dispute hold: A failed write is logged without the person
- **WHEN** the dispute cannot be stored after the hold
- **THEN** an ERROR line names the return and the dispute, and no line holds the id of the buyer, the reason or a link
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/dispute_test.go` `TestAHoldWithoutADisputeIsLoggedWithoutThePerson`

#### Scenario: Dispute hold: A write that hangs is given up
- **WHEN** the write of the dispute does not answer after `order` held the money
- **THEN** after 2 seconds the call returns `DEADLINE_EXCEEDED` and an ERROR line names the return and the dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestAWriteThatHangsIsGivenUp`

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

### Requirement: The award of a ruling is checked before the audit entry

`ResolveDispute` SHALL accept an `awarded_value` of 1 to `award_limit` with RESOLVED and BUYER_FAVOUR, exactly `award_limit` when `award_fixed`, and only 0 with every other status or ruling. It SHALL never read 0 as the whole. Every other value SHALL be `INVALID_ARGUMENT` with reason AWARD_INVALID and the metadata `award_limit` and `award_fixed`, before the audit entry and without a change. The check SHALL use the limit that is stored with the dispute and SHALL NOT call `order`. The accepted value SHALL be stored with the ruling in one statement.

#### Scenario: Dispute award: A part or the whole is awarded
- **WHEN** staff resolve disputes with a limit of 429000 for the buyer with an award of 1, of 200000 and of 429000
- **THEN** each returns OK, the dispute reads that award, and the DisputeChanged and the audit entry carry it
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_award_test.go` `TestStaffAwardAPartOrTheWhole`

#### Scenario: Dispute award: An award outside its limits is refused
- **WHEN** staff send a ruling for the buyer with an award of 0, of -1 and of 429001 for a limit of 429000, and of 200000 when only the whole can be awarded
- **THEN** each returns `INVALID_ARGUMENT` with reason AWARD_INVALID, `award_limit` "429000" and the right `award_fixed`, the dispute does not change, and 0 audit entries and 0 events are written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_award_test.go` `TestAnAwardOutsideItsLimitsIsRefusedBeforeTheAudit`

#### Scenario: Dispute award: Only a ruling for the buyer awards
- **WHEN** staff send an award of 1 with INVESTIGATING, with REJECTED and with a ruling for the seller
- **THEN** each returns `INVALID_ARGUMENT` with reason AWARD_INVALID and nothing changes
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_award_test.go` `TestOnlyARulingForTheBuyerAwards`

#### Scenario: Dispute award: A ruling does not wait for order
- **WHEN** staff rule for the buyer while `order` is down
- **THEN** the call returns OK, and the DisputeChanged waits in the outbox until it is relayed
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/dispute_award_test.go` `TestARulingDoesNotCallOrder`

### Requirement: Every dispute has a return, an award limit and a version

Every row of `disputes` SHALL have a `return_id`, and SHALL carry `ruling`, `awarded_value`, `award_limit`, `award_fixed` and `version`. The database SHALL refuse a row without a return, an award above its limit and an award without a ruling for the buyer. `CreateDispute`, `GetDispute`, `ListOrderDisputes`, `ListDisputes` and `ResolveDispute` SHALL return all six. `award_limit` SHALL have no default, so that a writer which does not know of holds cannot store a dispute.

#### Scenario: Dispute escalation: The database refuses a dispute that no ruling could fit
- **WHEN** a row with an empty `return_id`, one with an award above its limit, one with a negative award one with an award and a ruling for the seller, and one that does not name its limit are written
- **THEN** each write fails, and a row with an award equal to its limit and a ruling for the buyer is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/store/dispute_award_pg_test.go` `TestTheDatabaseRefusesADisputeWithoutAReturnOrAboveItsLimit`

#### Scenario: Dispute escalation: The migration leaves no dispute that nobody can rule on
- **GIVEN** the schema before this change with a dispute without a return, an OPEN and an INVESTIGATING one with a return, and one RESOLVED and one REJECTED with a return
- **WHEN** the migration runs, and then its way back
- **THEN** only the two closed disputes with a return are left, with version 1 and an award and a limit of 0, and the way back keeps them and restores the former index
- **VERIFIED BY**: `contexts/community/engagement/internal/store/dispute_award_pg_test.go` `TestTheMigrationRemovesDisputesWithoutAHold`

#### Scenario: Dispute escalation: GetDispute shows the link and the ruling
- **WHEN** a party of a return-linked dispute that was RESOLVED with BUYER_FAVOUR calls GetDispute
- **THEN** the response carries return_id and ruling `DISPUTE_RULING_BUYER_FAVOUR`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestGetDisputeCarriesReturnAndRuling`

### Requirement: A dispute moves only along its states

`EngagementService.ResolveDispute` SHALL allow only `OPEN -> INVESTIGATING`, `OPEN -> REJECTED` (spam), `INVESTIGATING -> INVESTIGATING` (note update), `INVESTIGATING -> RESOLVED` and `INVESTIGATING -> REJECTED`. Every other transition, including any move out of RESOLVED or REJECTED, SHALL return `FAILED_PRECONDITION` and write no audit event and no outbox row. RESOLVED SHALL require a `ruling` for the buyer or for the seller (`INVALID_ARGUMENT` otherwise, also for a number that the contract does not know); a ruling sent with a status other than RESOLVED SHALL be `INVALID_ARGUMENT`. Every status change, including the `OPEN -> INVESTIGATING` and `INVESTIGATING -> INVESTIGATING` updates, SHALL be a compare-and-set on the status the service read before deciding: a write whose stored status differs SHALL change nothing and return `FAILED_PRECONDITION`. A change of status SHALL raise `version` by 1 in the same statement; a new note alone SHALL NOT. The audit event of that attempt is not followed by any dispute write or outbox row.

#### Scenario: Dispute escalation: Open dispute moves to investigating
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a note on an OPEN dispute
- **THEN** the call returns OK, the status is INVESTIGATING, the version is 2, the note is stored, and exactly 1 DisputeChanged row with status INVESTIGATING is written
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeOpenToInvestigating`

#### Scenario: Dispute escalation: Investigating note can be updated
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a new note on an INVESTIGATING dispute
- **THEN** the call returns OK, the status stays INVESTIGATING, the stored note equals the new note, the version does not change and no DisputeChanged row is written
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeInvestigatingNoteUpdate`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestUpdateDisputeAppliesWhenStatusMatches`

#### Scenario: Dispute escalation: Open dispute cannot be resolved directly
- **WHEN** an admin calls ResolveDispute with status RESOLVED, with and without a ruling, on an OPEN dispute
- **THEN** each call returns `FAILED_PRECONDITION`, the status stays OPEN, 0 audit events are written and 0 DisputeChanged rows are written by the calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeOpenToResolvedRefused`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestResolveDisputeOpenToResolvedRefused`

#### Scenario: Dispute escalation: Open dispute can be rejected as spam
- **WHEN** an admin calls ResolveDispute with status REJECTED and no ruling on an OPEN dispute
- **THEN** the call returns OK, the status is REJECTED, exactly 1 `dispute.resolve` audit event and exactly 1 DisputeChanged row with status REJECTED, previous status OPEN and ruling unspecified are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeOpenToRejectedAllowed`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestRejectingAnOpenDisputeNamesWhereItCameFrom`

#### Scenario: Dispute escalation: Closed dispute stays closed
- **WHEN** an admin calls ResolveDispute with any status on a RESOLVED or REJECTED dispute
- **THEN** the call returns `FAILED_PRECONDITION`, the dispute is unchanged and 0 audit events are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeClosedRefused`

#### Scenario: Dispute escalation: Return-linked resolution needs a ruling
- **WHEN** an admin calls ResolveDispute with status RESOLVED on an INVESTIGATING dispute, once with ruling unspecified and once with the ruling number 7
- **THEN** each call returns `INVALID_ARGUMENT`, the status stays INVESTIGATING and 0 audit events are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveReturnLinkedWithoutRulingInvalid`

#### Scenario: Dispute escalation: Ruling on a non-resolving status is invalid
- **WHEN** an admin calls ResolveDispute with ruling BUYER_FAVOUR and status INVESTIGATING on an OPEN dispute, then with status REJECTED on an INVESTIGATING dispute
- **THEN** each call returns `INVALID_ARGUMENT`, the dispute is unchanged and 0 audit events are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveRulingWithNonResolvedStatusInvalid`

#### Scenario: Dispute escalation: Concurrent resolutions apply once
- **WHEN** two admins call ResolveDispute with RESOLVED at the same time on one INVESTIGATING dispute
- **THEN** exactly 1 call returns OK, the other returns `FAILED_PRECONDITION`, the version rises by 1, and exactly 1 DisputeChanged row with status RESOLVED is written
- **VERIFIED BY**: `engagement` `internal/store` `TestResolveDisputeCompareAndSetOnce`

#### Scenario: Dispute escalation: Non-admin cannot rule
- **WHEN** the claimant, the defendant and an anonymous caller each call ResolveDispute with a ruling
- **THEN** the claimant and the defendant get `PERMISSION_DENIED`, the anonymous caller gets `UNAUTHENTICATED`, and the dispute is unchanged
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeRulingNonAdminDenied`

#### Scenario: Dispute escalation: A stale investigating update does not reopen a resolved dispute
- **WHEN** admin B read a dispute as INVESTIGATING, admin A resolved it with ruling BUYER_FAVOUR, and then B calls ResolveDispute with status INVESTIGATING and a note
- **THEN** B's call returns `FAILED_PRECONDITION`, the dispute stays RESOLVED with ruling BUYER_FAVOUR and A's resolution note, and exactly 1 DisputeChanged row with status RESOLVED exists
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeStaleInvestigatingUpdateRefused`
- **VERIFIED BY**: `engagement` `internal/store` `TestUpdateDisputeGuardedOnStatus`

#### Scenario: Dispute escalation: A guarded note update applies when the status is unchanged
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a new note on an INVESTIGATING dispute nobody else touched
- **THEN** the call returns OK and the stored note equals the new note
- **VERIFIED BY**: `engagement` `internal/store` `TestUpdateDisputeAppliesWhenStatusMatches`

#### Scenario: Dispute escalation: A guarded update on a missing dispute is NotFound
- **WHEN** the repository `UpdateDispute` is called with an id that does not exist
- **THEN** it returns `ErrDisputeNotFound` and not `ErrDisputeNotInState`
- **VERIFIED BY**: `engagement` `internal/store` `TestUpdateDisputeMissingIsNotFound`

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
