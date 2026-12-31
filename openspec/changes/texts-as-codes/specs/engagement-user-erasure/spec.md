## MODIFIED Requirements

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
