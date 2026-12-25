## ADDED Requirements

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
