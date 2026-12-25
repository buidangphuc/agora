## ADDED Requirements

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

## REMOVED Requirements

### Requirement: Personal activity data is deleted

**Reason**: The check-ins and the loyalty account leave `engagement`; the text names tables that no longer exist.

**Migration**: See the requirement "Personal activity data is erased" and the capability `xu-account`.
