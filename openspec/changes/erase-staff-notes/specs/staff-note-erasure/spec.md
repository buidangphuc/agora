## ADDED Requirements

### Requirement: audit empties the notes about an erased account

On `UserErased` on `identity.events`, `audit` SHALL set to the empty string the typed-text key of each audit event about that account: `note` of `user.set_status` whose target is the user and of `listing.moderate` whose `seller_id` is the user, and, where `about_user_ids` names the user, `reason` of `review.hide` and `review.unhide`, `resolution` of `dispute.resolve`, `resolution_note` of `report.resolve` and `note` of `referral.reward_resolve`. It SHALL keep the event, its actor, action, target, time and every other key. A redelivery SHALL change nothing. A record that cannot be read or has no user id SHALL go to the dead letters, and a store failure SHALL be retried.

#### Scenario: Audit notes: The notes are emptied and the codes stay
- **WHEN** `UserErased` of a user named by events of the seven actions is applied twice
- **THEN** the note key of each is empty, every other key, the actor and the time are unchanged, events about other users are unchanged and the second run changes nothing
- **VERIFIED BY**: `contexts/audit/audit/internal/store/erase_notes_pg_test.go` `TestErasingAnAccountEmptiesTheNotesInTheAuditTrail`

#### Scenario: Audit notes: Only UserErased is applied
- **WHEN** the consumer reads another identity event and then `UserErased`
- **THEN** only the second empties notes, for that user
- **VERIFIED BY**: `contexts/audit/audit/internal/events/erasure_test.go` `TestUserErasedEmptiesTheNotesOfThatUser`

#### Scenario: Audit notes: A bad record and a failing store
- **WHEN** the record is unreadable or has no user id, or the store fails
- **THEN** the first two go to the dead letters and the third is retried
- **VERIFIED BY**: `contexts/audit/audit/internal/events/erasure_test.go` `TestAnUnreadableErasureIsPermanentAndAStoreFailureIsRetried`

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
