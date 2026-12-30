## ADDED Requirements

### Requirement: The engagement consumer records a review_unhidden fact
The engagement consumer SHALL map an envelope of type `platform.engagement.v1.ReviewUnhidden` to one `engagement_facts` row with `fact = review_unhidden`, the payload `review_id` and `listing_id`, empty user and seller, NULL rating and `occurred_at` equal to `unhidden_at` (the envelope time when it is unset). The `review_created` and `review_hidden` rows SHALL stay untouched.

#### Scenario: A ReviewUnhidden envelope maps to a review_unhidden fact
- **WHEN** an envelope of type `platform.engagement.v1.ReviewUnhidden` is mapped, with and without `unhidden_at`
- **THEN** the record holds the fact, the review, the listing and the payload time, or the envelope time
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/engagement_test.go` `TestEngagementFactFromEnvelopeReviewUnhidden`

#### Scenario: The history of a review is append-only
- **WHEN** a review is created, hidden and shown, and the last event is delivered twice
- **THEN** the warehouse holds one row of each fact with the same review id, and only the created row has a rating
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/review_unhidden_test.go` `TestReviewUnhiddenKeepsTheHistory`

#### Scenario: A corrupt ReviewUnhidden payload is an error
- **WHEN** the payload of a ReviewUnhidden envelope is not valid protobuf
- **THEN** the mapping returns an error that sends the record to the DLQ
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/engagement_test.go` `TestEngagementFactFromEnvelopeReviewUnhidden`
