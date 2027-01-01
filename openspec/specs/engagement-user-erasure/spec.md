# engagement-user-erasure Specification

## Purpose
Removes the identity and the personal activity of an erased user from `engagement`, and keeps reviews and Q&A without their author.

## Requirements

### Requirement: Reviews and Q&A keep their content and lose their author

On `identity.events/UserErased` `engagement` SHALL keep the rating and text of the user's reviews, questions and
answers, and their rows SHALL no longer carry the user id. For reviews it SHALL store an empty author name and answer
`author_erased`, from which the apps write "Người dùng đã xóa". It SHALL clear `hide_reason` on the user's reviews, and SHALL clear
`hidden_by` where it equals the user.

#### Scenario: A review keeps rating and text under an anonymised author

- **WHEN** a `UserErased` event for a user with a 4-star review "Giao nhanh" is consumed
- **THEN** the review is still returned by `ListReviews` with rating 4 and comment "Giao nhanh", an empty author name and the erased author mark
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseReviewKeepsRatingAndTextUnderAnonymisedAuthor`; `contexts/community/engagement/internal/app/app_test.go` `TestErasureIsReachableOnlyThroughTheIdentityTopic`

#### Scenario: A question and its answers keep their text under an anonymised author

- **WHEN** a `UserErased` event for a user who asked one question and answered another is consumed
- **THEN** both texts are still listed on the product page and neither row carries the erased user id
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseQuestionAndAnswersKeepTextUnderAnonymisedAuthor`

#### Scenario: The listing rating is unchanged

- **WHEN** a `UserErased` event for the author of one of three reviews of a listing is consumed
- **THEN** the listing's review count stays 3 and its average rating is the same as before
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseListingRatingUnchanged`

#### Scenario: The moderation reason of an erased author is cleared

- **WHEN** a `UserErased` event is consumed for the author of a review an admin had hidden with a reason
- **THEN** the review's `hide_reason` is empty, `hidden_at` is still set and the review is still hidden from buyers
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseClearsHideReasonOfErasedAuthor`

#### Scenario: An erased moderator no longer appears as hidden_by

- **WHEN** a `UserErased` event is consumed for an admin who hid two reviews written by other users
- **THEN** `hidden_by` is empty on both reviews, `hide_reason` of those reviews is unchanged and both are still hidden
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseErasedModeratorNoLongerHiddenBy`

#### Scenario: Other users' content is untouched

- **WHEN** a `UserErased` event for user A is consumed and user B has a review, a question and a favourite
- **THEN** every row of user B is byte-identical to its state before the event
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseOtherUsersContentUntouched`

#### Scenario: Erasure is reachable only through the identity topic

- **WHEN** a `UserErased` record is produced to a topic other than `identity.events`, or a user principal calls any `engagement` RPC naming another user
- **THEN** no data of the named user is erased or changed
- **VERIFIED BY**: `contexts/community/engagement/internal/app/app_test.go` `TestErasureIsReachableOnlyThroughTheIdentityTopic`

#### Scenario: The apps name an erased author
- **WHEN** a review whose author was erased is listed in the buyer, seller or admin app
- **THEN** the answer of `engagement` carries `author_erased` and each app shows "Người dùng đã xóa"
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/review_name_test.go` `TestListReviewsMarksAnErasedAuthor`, `apps/buyer/src/lib/gateway/reviews.test.ts` `names an erased author as deleted`, `apps/seller/src/lib/gateway/reviews.test.ts` `is named as deleted`, `apps/admin/src/lib/gateway/reviews.test.ts` `is named as deleted`

### Requirement: The engagement erasure consumer is idempotent and fail-visible

The `engagement` consumer SHALL use its own consumer group and the DLQ `identity.events.engagement.dlq`, SHALL apply
each event in one transaction, SHALL skip event types other than `UserErased`, and SHALL produce the same end state
on replay.

#### Scenario: A replayed event changes nothing

- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery returns no error and the table contents equal the state after the first delivery
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseReplayChangesNothing`, `contexts/community/engagement/internal/events/identity_test.go` `TestIdentityReplayedUserErasedReturnsNoError`

#### Scenario: A malformed event goes to the DLQ

- **WHEN** a record on `identity.events` is not a valid `EventEnvelope`, or a `UserErased` payload has an empty `user_id`
- **THEN** the record is published to `identity.events.engagement.dlq` without retry and no row changes
- **VERIFIED BY**: `contexts/community/engagement/internal/events/consumer_test.go` `TestMalformedIdentityRecordsAreDeadLettered`

#### Scenario: A store failure rolls back and is retried

- **WHEN** the erase transaction fails half-way because Postgres is unavailable
- **THEN** no table keeps a partial change, the record is retried up to 5 times, and after the database returns the erasure completes with the DLQ empty
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseRollsBackOnFailure`

#### Scenario: Other identity events are ignored

- **WHEN** a `UserStatusChanged` event for a user is consumed
- **THEN** no row of that user changes and nothing is published to the DLQ
- **VERIFIED BY**: `contexts/community/engagement/internal/events/identity_test.go` `TestIdentityIgnoresOtherEventTypes`

#### Scenario: Erasure completes within one hour

- **WHEN** a `UserErased` event is published to `identity.events` for a user holding 1000 rows across the tables
- **THEN** every row is erased or anonymised within 1 h and the store transaction takes at most 5 s
- **VERIFIED BY**: no automated test (performance figure or environment check)

#### Scenario: The erased id is not logged

- **WHEN** the consumer handles a `UserErased` event
- **THEN** the service log holds a count and a hashed id and no line contains the raw user id
- **VERIFIED BY**: `contexts/community/engagement/internal/events/identity_test.go` `TestIdentityErasureLogsNoRawUserID`

### Requirement: Disputes lose the erased user's id and the free text the user wrote

On `identity.events/UserErased` `engagement` SHALL, in the same transaction as the other erasure steps, replace the user's id in `disputes.claimant_id` and `disputes.defendant_id` with the anonymous value `erased`, and for every dispute the user filed as claimant SHALL set `reason` to the empty string and `evidence_urls` to an empty list. It SHALL keep the dispute row, its status, `order_id`, `return_id`, `resolution`, `ruling`, award, limit and version in every status, SHALL NOT change disputes of other users, and SHALL NOT change `DisputeChanged` facts already written, which name neither party in the payload or in the envelope. The step SHALL be idempotent: a replay changes nothing.

#### Scenario: A claimant's dispute is anonymised and its free text blanked
- **WHEN** a `UserErased` event is consumed for a buyer who filed one RESOLVED dispute with reason "Hàng giả" and two evidence URLs, ruling BUYER_FAVOUR
- **THEN** the dispute row still exists with status RESOLVED and ruling BUYER_FAVOUR, `claimant_id` is `erased`, `reason` is empty, `evidence_urls` is empty, and `defendant_id` is unchanged
- **VERIFIED BY**: `engagement` `internal/store` `TestEraseAnonymisesClaimantDisputeAndBlanksFreeText`

#### Scenario: A defendant's id is anonymised and the claimant's text stays
- **WHEN** a `UserErased` event is consumed for a seller who is the defendant of an OPEN dispute whose claimant wrote a reason and one evidence URL
- **THEN** `defendant_id` is `erased`, the claimant's `reason`, `evidence_urls` and `claimant_id` are unchanged, and the status is still OPEN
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

### Requirement: Public counts stay after an erasure

On `identity.events/UserErased` `engagement` SHALL keep the favourite count of a listing and the helpful count of a review as they were, although it deletes the favourites and the helpful votes of the user. The counts hold no user id.

#### Scenario: The favourite and helpful counts stay

- **WHEN** a `UserErased` event is consumed for one of two users who both favoured a listing and marked a review as helpful
- **THEN** the favourite count of the listing and the helpful count of the review stay 2, and only the favourite and the vote of the other user are left
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_counts_pg_test.go` `TestEraseKeepsTheFavouriteAndHelpfulCounts`

#### Scenario: A repeated event does not lower the counts

- **WHEN** the same `UserErased` event is consumed again
- **THEN** it does not fail and does not change the favourite count, the helpful count, the favourites or the votes that are left
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_counts_pg_test.go` `TestEraseKeepsTheFavouriteAndHelpfulCounts`

### Requirement: Personal activity data is erased

On `identity.events/UserErased` `engagement` SHALL delete the user's favourites, follows (as follower and as
followed seller), reports filed by the user, helpful votes, wishlist collections and items, and view history.

#### Scenario: Favourites, follows and reports filed by the user are deleted

- **WHEN** a `UserErased` event is consumed for a user with 2 favourites, 1 follow, 1 report filed and 1 helpful vote
- **THEN** zero rows keyed by that user remain in `favorites`, `follows`, `reports` (as `reporter_id`) and `review_helpful_votes`
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseDeletesFavouritesFollowsReportsAndVotes`

#### Scenario: An erased seller loses their followers

- **WHEN** a `UserErased` event is consumed for a seller followed by 3 buyers
- **THEN** zero `follows` rows with that `seller_id` remain and each follower's other follows are unchanged
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseErasedSellerLosesFollowers`; `contexts/community/engagement/internal/app/app_test.go` `TestErasureIsReachableOnlyThroughTheIdentityTopic`

#### Scenario: Collections and history are deleted

- **WHEN** a `UserErased` event is consumed for a user with a collection of 2 items and 5 viewed listings
- **THEN** zero rows keyed by that user remain in `collections`, `collection_items` and `view_history`
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseDeletesCollectionsAndHistory`

#### Scenario: Reports about the erased user's content stay open

- **WHEN** a `UserErased` event is consumed for the author of a listing review that another user reported
- **THEN** that report row still exists with its status unchanged
- **VERIFIED BY**: `contexts/community/engagement/internal/store/erase_pg_test.go` `TestEraseReportsAboutErasedContentStayOpen`

#### Scenario: An event without a user id deletes nothing

- **WHEN** a `UserErased` event with an empty `user_id` is consumed
- **THEN** it is rejected to the DLQ and no favourite, follow or report row of any user is deleted
- **VERIFIED BY**: `contexts/community/engagement/internal/events/identity_test.go` `TestIdentityEmptyUserIDDeletesNothing`

### Requirement: Erasing a seller deletes the replies of the seller
The erasure of a user SHALL delete the review replies the user wrote as a seller. The reviews SHALL stay.

#### Scenario: The replies of an erased seller are gone
- **WHEN** a seller with replies is erased, and the erasure is delivered again
- **THEN** the replies of this seller are deleted, those of other sellers and all reviews stay, and the second erasure changes nothing
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestEraseDeletesTheRepliesOfTheSeller`

#### Scenario: A failed erasure deletes no reply
- **WHEN** the erasure fails in a later step
- **THEN** the replies are still there
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestFailedEraseKeepsTheReplies`
