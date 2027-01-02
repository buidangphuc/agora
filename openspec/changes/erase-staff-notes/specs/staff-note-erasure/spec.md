## ADDED Requirements

### Requirement: audit empties the notes about an erased account

On `UserErased` on `identity.events`, `audit` SHALL set to the empty string the typed-text key of each audit event about that account: `note` of `user.set_status` whose target is the user and of `listing.moderate` whose `seller_id` is the user, and, where `about_user_ids` names the user, `reason` of `review.hide` and `review.unhide`, `resolution` of `dispute.resolve`, `resolution_note` of `report.resolve` and `note` of `referral.reward_resolve`. Where `erasure_reporter_id` of a `report.resolve` event is the user, it SHALL set `resolution_note` to the empty string and remove `erasure_reporter_id`. It SHALL keep the event, its actor, action, target, time and every other key. A redelivery SHALL change nothing. A record that cannot be read or has no user id SHALL go to the dead letters, and a store failure SHALL be retried.

#### Scenario: Audit notes: The notes are emptied and the codes stay
- **WHEN** `UserErased` of a user named by events of the seven actions, also as the reporter of a report whose seller is another account, is applied twice
- **THEN** the note key of each is empty, `erasure_reporter_id` that named the user is gone, every other key, the actor and the time are unchanged, events about other users are unchanged and the second run changes nothing
- **VERIFIED BY**: `contexts/audit/audit/internal/store/erase_notes_pg_test.go` `TestErasingAnAccountEmptiesTheNotesInTheAuditTrail`

#### Scenario: Audit notes: Only UserErased is applied
- **WHEN** the consumer reads another identity event and then `UserErased`
- **THEN** only the second empties notes, for that user
- **VERIFIED BY**: `contexts/audit/audit/internal/events/erasure_test.go` `TestUserErasedEmptiesTheNotesOfThatUser`

#### Scenario: Audit notes: A bad record and a failing store
- **WHEN** the record is unreadable or has no user id, or the store fails
- **THEN** the first two go to the dead letters and the third is retried
- **VERIFIED BY**: `contexts/audit/audit/internal/events/erasure_test.go` `TestAnUnreadableErasureIsPermanentAndAStoreFailureIsRetried`

### Requirement: Decisions name the accounts they are about for the erasure

The audit event of `dispute.resolve` SHALL name the claimant and the defendant in `about_user_ids`, `review.hide` and `review.unhide` the author, `report.resolve` the sellers of the listing, and `referral.reward_resolve` the referrer, the referee and the seller. `report.resolve` SHALL name the reporter apart from them, in `erasure_reporter_id`.

#### Scenario: Audit notes: Engagement decisions name their accounts
- **WHEN** staff hide a review, resolve a dispute and resolve a report
- **THEN** each event names the accounts it is about, and the report event names the reporter in `erasure_reporter_id`, with `about_user_ids` without the reporter
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/gates_test.go` `TestGateWritesAuditBeforeStateChange`; `contexts/community/engagement/internal/engagement/report_test.go` `TestResolveReportAuditEventFields_Service`; `contexts/community/engagement/internal/rpc/disputes_audit_test.go` `TestResolveDisputeWritesAuditEvent`; `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewIsAudited`

#### Scenario: Audit notes: A referral decision names its accounts
- **WHEN** staff resolve a held reward
- **THEN** `about_user_ids` holds the referrer, the referee and the seller
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestADecisionIsAuditedFirst`

### Requirement: The reporter id kept for the erasure is hidden and does not outlive the report

`audit` SHALL leave `erasure_reporter_id` out of every event it answers, and SHALL not log it. It SHALL remove the key from each `report.resolve` event older than `REPORT_RETENTION_DAYS` (default 730, the term after which `engagement` removes the reporter from a closed report), at start and every `REPORT_SWEEP_INTERVAL` (default 24h), and keep the rest of the event. A value of either that is not positive SHALL fail the start.

#### Scenario: Audit notes: No answer shows the reporter
- **WHEN** staff with `audit.view` read a `report.resolve` event that names a reporter
- **THEN** the metadata has every other key and no `erasure_reporter_id`
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/reporter_hidden_test.go` `TestNoAnswerShowsTheReporterKeptForErasure`

#### Scenario: Audit notes: The reporter leaves the log after the term
- **WHEN** one `report.resolve` event is older than the term and one is younger, and `audit` runs
- **THEN** the older one loses `erasure_reporter_id` and nothing else, and the younger one keeps it
- **VERIFIED BY**: `contexts/audit/audit/internal/store/forget_reporters_pg_test.go` `TestTheReporterLeavesTheTrailAfterTheTerm`; `contexts/audit/audit/internal/app/app_test.go` `TestRunForgetsTheReportersPastTheTerm`

#### Scenario: Audit notes: The term is set and refused when not positive
- **WHEN** `Load` runs with no term variables, and then with each set to 0
- **THEN** the term is 730 days and the interval 24 hours, and 0 is refused by name
- **VERIFIED BY**: `contexts/audit/audit/internal/config/config_test.go` `TestLoadNamesTheTermOfTheReporterIDs`

### Requirement: Staff notes are emptied where they are stored

On `UserErased` the owning context SHALL set the staff note to the empty string and keep the code, the actor, the time and the money: `engagement` `disputes.resolution` of a dispute whose claimant or defendant is the user and `reports.resolution_note` of a report about a listing of the user, also when the listing was taken down before the report was resolved or before the erasure, for which `engagement` keeps the seller of each published listing until that seller is erased; `referral` `referral_rewards.note` where the user is referrer, referee or seller; `logistics` `parcel_events.note` of the parcels whose buyer or seller is the user; `payment` `provider_refunds.note` of the money of that buyer, marked `note_erased`, which alone lets a refund with the reason `other` have no note. Notes about other accounts SHALL NOT change.

#### Scenario: Staff notes: Disputes and reports
- **WHEN** an account that is claimant, defendant and seller of reported listings is erased
- **THEN** those resolutions and notes are empty and all others are unchanged
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_notes_pg_test.go` `TestErasingAnAccountEmptiesTheStaffNotesAboutIt`

#### Scenario: Staff notes: A report about a taken-down listing
- **WHEN** a listing is taken down after it was reported, staff then resolve the report and the seller is erased
- **THEN** the audit metadata names the seller and the resolution note is empty
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/report_takedown_pg_test.go` `TestTheNoteOfATakenDownListingStaysTiedToItsSeller`

#### Scenario: Staff notes: Referral review
- **WHEN** an account that is referrer, referee or seller of reviewed rewards is erased
- **THEN** their notes are empty, the decision and its actor stay and another reward keeps its note
- **VERIFIED BY**: `contexts/growth/referral/internal/store/erasure_note_pg_test.go` `TestEraseUserEmptiesTheReviewNotesAboutThem`

#### Scenario: Staff notes: Parcel moves
- **WHEN** the buyer of one parcel and the seller of another are erased
- **THEN** the move notes of both are empty and a third parcel keeps its note
- **VERIFIED BY**: `contexts/logistics/logistics/internal/store/erase_note_test.go` `TestErasingAnAccountEmptiesTheNotesOfItsParcels`

#### Scenario: Staff notes: Refunds paid by hand
- **WHEN** a buyer is erased who has refunds paid by hand, one of them with the reason `other`
- **THEN** both notes are empty with reason, reference and actor kept, and a note of another buyer stays and cannot be emptied
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_note_erasure_test.go` `TestErasingABuyerEmptiesTheNotesOfTheirRefunds`
