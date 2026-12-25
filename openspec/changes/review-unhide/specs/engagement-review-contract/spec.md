## ADDED Requirements

### Requirement: EngagementService exposes UnhideReview and ListHiddenReviews
`EngagementService` SHALL declare `UnhideReview(UnhideReviewRequest{review_id, reason}) returns (UnhideReviewResponse{})` and `ListHiddenReviews(ListHiddenReviewsRequest{listing_id, page}) returns (ListHiddenReviewsResponse{reviews, page})`, where a `HiddenReview` holds `review`, `hidden_at` and `reason`. `events.proto` SHALL define `ReviewUnhidden` with exactly `review_id`, `listing_id` and `unhidden_at`. No message SHALL name the moderator.

#### Scenario: The messages have the agreed fields
- **WHEN** the compiled descriptors are read
- **THEN** the RPCs, the requests, `HiddenReview` and `ReviewUnhidden` have exactly these fields
- **VERIFIED BY**: `contracts/platform/engagement/v1/reviewunhide_contract_test.go` `TestUnhideContractShape`

#### Scenario: A moderator field is an error
- **WHEN** a field with `hidden_by`, `moderator`, `admin` or `actor` in its name is in one of the messages
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/platform/engagement/v1/reviewunhide_contract_test.go` `TestUnhideContractNamesNoModerator`
