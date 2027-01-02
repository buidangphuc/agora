## MODIFIED Requirements

### Requirement: Disputes lose the erased user's id and the free text the user wrote

On `identity.events/UserErased` `engagement` SHALL, in the same transaction as the other erasure steps, replace the user's id in `disputes.claimant_id` and `disputes.defendant_id` with the anonymous value `erased`, and for every dispute the user filed as claimant SHALL set `reason` to the empty string and `evidence_urls` to an empty list. It SHALL keep the dispute row, its status, `order_id`, `return_id`, `ruling`, award, limit and version in every status, SHALL set `resolution`, the note of staff, to the empty string for every dispute in which the user is claimant or defendant, SHALL NOT change disputes of other users, and SHALL NOT change `DisputeChanged` facts already written, which name neither party in the payload or in the envelope. The step SHALL be idempotent: a replay changes nothing.

#### Scenario: A claimant's dispute is anonymised and its free text blanked
- **WHEN** a `UserErased` event is consumed for a buyer who filed one RESOLVED dispute with reason "Hàng giả" and two evidence URLs, ruling BUYER_FAVOUR
- **THEN** the dispute row still exists with status RESOLVED and ruling BUYER_FAVOUR, `claimant_id` is `erased`, `reason` is empty, `evidence_urls` is empty, and `defendant_id` is unchanged
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseAnonymisesClaimantDisputeAndBlanksFreeText`

#### Scenario: A defendant's id is anonymised and the claimant's text stays
- **WHEN** a `UserErased` event is consumed for a seller who is the defendant of an OPEN dispute whose claimant wrote a reason and one evidence URL
- **THEN** `defendant_id` is `erased`, the claimant's `reason`, `evidence_urls` and `claimant_id` are unchanged, `resolution` is empty, and the status is still OPEN
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseAnonymisesDefendantOnly`

#### Scenario: An open dispute of the erased user is kept open
- **WHEN** a `UserErased` event is consumed for the claimant of an INVESTIGATING dispute
- **THEN** the dispute is still INVESTIGATING, an admin can still resolve it, and the resolution writes one `DisputeChanged` for the order that names neither party and has no principal
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseKeepsOpenDisputeResolvable`

#### Scenario: Other users' disputes are untouched
- **WHEN** a `UserErased` event for user A is consumed and user B is the claimant of another dispute
- **THEN** every column of B's dispute is unchanged
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseOtherUsersContentUntouched`

#### Scenario: A replay of the dispute step changes nothing
- **WHEN** the same `UserErased` event is applied twice
- **THEN** the second application reports no change in `disputes` and the table equals its state after the first
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseReplayChangesNothing`

#### Scenario: A failure after the dispute step rolls the dispute step back
- **WHEN** a later erasure step fails after the disputes step ran
- **THEN** the transaction rolls back and the dispute still carries the original ids and text
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseRollsBackOnFailure`
