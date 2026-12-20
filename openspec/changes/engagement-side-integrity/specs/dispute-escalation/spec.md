## MODIFIED Requirements

### Requirement: Dispute state machine is enforced

`EngagementService.ResolveDispute` SHALL allow only `OPEN -> INVESTIGATING`, `OPEN -> REJECTED` (spam), `INVESTIGATING -> INVESTIGATING` (note update), `INVESTIGATING -> RESOLVED` and `INVESTIGATING -> REJECTED`. Every other transition, including any move out of RESOLVED or REJECTED, SHALL return `FAILED_PRECONDITION` and write no audit event and no outbox row. RESOLVED on a return-linked dispute SHALL require a `ruling` (`INVALID_ARGUMENT` otherwise); a ruling sent with a status other than RESOLVED SHALL be `INVALID_ARGUMENT`. Every status change, including the `OPEN -> INVESTIGATING` and `INVESTIGATING -> INVESTIGATING` updates, SHALL be a compare-and-set on the status the service read before deciding: a write whose stored status differs SHALL change nothing and return `FAILED_PRECONDITION`, and the audit event of that attempt is not followed by any dispute write or outbox row.

#### Scenario: Dispute escalation: Open dispute moves to investigating
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a note on an OPEN dispute
- **THEN** the call returns OK, the status is INVESTIGATING, the note is stored, and no DisputeResolved row is written
- **VERIFIED BY**: team-engagement `internal/service` `TestResolveDisputeOpenToInvestigating`

#### Scenario: Dispute escalation: Investigating note can be updated
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a new note on an INVESTIGATING dispute
- **THEN** the call returns OK, the status stays INVESTIGATING and the stored note equals the new note
- **VERIFIED BY**: team-engagement `internal/service` `TestResolveDisputeInvestigatingNoteUpdate`

#### Scenario: Dispute escalation: Open dispute cannot be resolved directly
- **WHEN** an admin calls ResolveDispute with status RESOLVED, with and without a ruling, on an OPEN dispute
- **THEN** each call returns `FAILED_PRECONDITION`, the status stays OPEN, 0 audit events are written and 0 DisputeResolved rows exist
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveDisputeOpenToResolvedRefused`; platform-e2e `engagement/dispute_escalation.feature` "Dispute escalation: Open dispute cannot be resolved directly"

#### Scenario: Dispute escalation: Open dispute can be rejected as spam
- **WHEN** an admin calls ResolveDispute with status REJECTED and no ruling on an OPEN dispute
- **THEN** the call returns OK, the status is REJECTED, exactly 1 `dispute.resolve` audit event and exactly 1 DisputeResolved row with status REJECTED and ruling unspecified are written
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveDisputeOpenToRejectedAllowed`

#### Scenario: Dispute escalation: Closed dispute stays closed
- **WHEN** an admin calls ResolveDispute with any status on a RESOLVED or REJECTED dispute
- **THEN** the call returns `FAILED_PRECONDITION`, the dispute is unchanged and 0 audit events are written
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveDisputeClosedRefused`

#### Scenario: Dispute escalation: Return-linked resolution needs a ruling
- **WHEN** an admin calls ResolveDispute with status RESOLVED and ruling unspecified on an INVESTIGATING dispute that has a return_id
- **THEN** the call returns `INVALID_ARGUMENT`, the status stays INVESTIGATING and 0 audit events are written
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveReturnLinkedWithoutRulingInvalid`

#### Scenario: Dispute escalation: Ruling on a non-resolving status is invalid
- **WHEN** an admin calls ResolveDispute with ruling BUYER_FAVOUR and status INVESTIGATING on an OPEN dispute, then with status REJECTED on an INVESTIGATING dispute
- **THEN** each call returns `INVALID_ARGUMENT`, the dispute is unchanged and 0 audit events are written
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveRulingWithNonResolvedStatusInvalid`

#### Scenario: Dispute escalation: Dispute without a return resolves without a ruling
- **WHEN** an admin calls ResolveDispute with status RESOLVED and no ruling on an INVESTIGATING dispute whose return_id is empty
- **THEN** the call returns OK and the status is RESOLVED
- **VERIFIED BY**: team-engagement `internal/service` `TestResolveDisputeWithoutReturnNoRulingNeeded`

#### Scenario: Dispute escalation: Concurrent resolutions apply once
- **WHEN** two admins call ResolveDispute with RESOLVED at the same time on one INVESTIGATING dispute
- **THEN** exactly 1 call returns OK, the other returns `FAILED_PRECONDITION`, and exactly 1 DisputeResolved row is written
- **VERIFIED BY**: team-engagement `internal/repository` `TestResolveDisputeCompareAndSetOnce`

#### Scenario: Dispute escalation: Non-admin cannot rule
- **WHEN** the claimant, the defendant and an anonymous caller each call ResolveDispute with a ruling
- **THEN** the claimant and the defendant get `PERMISSION_DENIED`, the anonymous caller gets `UNAUTHENTICATED`, and the dispute is unchanged
- **VERIFIED BY**: team-engagement `internal/handler` `TestResolveDisputeRulingNonAdminDenied`

#### Scenario: Dispute escalation: A stale investigating update does not reopen a resolved dispute
- **WHEN** admin B read a dispute as INVESTIGATING, admin A resolved it with ruling BUYER_FAVOUR, and then B calls ResolveDispute with status INVESTIGATING and a note
- **THEN** B's call returns `FAILED_PRECONDITION`, the dispute stays RESOLVED with ruling BUYER_FAVOUR and A's resolution note, and exactly 1 DisputeResolved row exists
- **VERIFIED BY**: team-engagement `internal/engagement` `TestResolveDisputeStaleInvestigatingUpdateRefused`
- **VERIFIED BY**: team-engagement `internal/store` `TestUpdateDisputeGuardedOnStatus`

#### Scenario: Dispute escalation: A guarded note update applies when the status is unchanged
- **WHEN** an admin calls ResolveDispute with status INVESTIGATING and a new note on an INVESTIGATING dispute nobody else touched
- **THEN** the call returns OK and the stored note equals the new note
- **VERIFIED BY**: team-engagement `internal/store` `TestUpdateDisputeAppliesWhenStatusMatches`

#### Scenario: Dispute escalation: A guarded update on a missing dispute is NotFound
- **WHEN** the repository `UpdateDispute` is called with an id that does not exist
- **THEN** it returns `ErrDisputeNotFound` and not `ErrDisputeNotInState`
- **VERIFIED BY**: team-engagement `internal/store` `TestUpdateDisputeMissingIsNotFound`
