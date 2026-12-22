## MODIFIED Requirements

### Requirement: Paging keeps the cursors and limits clients already hold

List RPCs SHALL clamp page sizes with `pagination.Clamp` to the current defaults and maxima (favourites, follows, followed-listings feed, recently viewed and collection items: default 50, maximum 100; reviews, disputes and reports: default 20, maximum 100). `ListQuestionsByListing` SHALL clamp the same way with default 20 and maximum 100: a page size above 100 now returns 100 items, where it returned 20 before (accepted: the SDK clamp replaces the reset to the default); it SHALL honour `page.cursor` as a decimal row offset (the review cursor pattern) and return `next_cursor` as the decimal offset of the next row while rows remain and an empty string on the last page, and its total is unchanged. The cursor encodings SHALL stay as before: the feed cursor, the dispute cursor `base64url("<unix-micro>|<id>")`, the report cursor, the review offset cursor and the question offset cursor. Malformed cursors SHALL behave as the error table requirement lists them, RPC by RPC.

#### Scenario: Engagement SDK: A cursor from before the migration still works
- **WHEN** `ListDisputes` is called with a cursor produced by `base64url("1760000000000000|D7")`
- **THEN** the page starts after that dispute and the call returns OK
- **VERIFIED BY**: team-engagement `internal/store` `TestDisputeCursorFormatUnchanged`

#### Scenario: Engagement SDK: Page size above the maximum is clamped
- **WHEN** `ListFavorites` is called with page size 101 over 150 favourites, then with page size 100
- **THEN** the first call returns at most 100 items and a next cursor, and the second returns 100 items
- **VERIFIED BY**: team-engagement `internal/store` `TestPageSizeClampBoundary`

#### Scenario: Engagement SDK: Default page sizes per list
- **WHEN** `ListFavorites`, `ListFollowedSellers`, `GetRecentlyViewed`, `ListReviews`, `ListDisputes` and `ListReports` are called with page size 0 over 150 rows, and `ListDisputes` and `ListReports` with page size 101
- **THEN** the first three return 50 items, `ListReviews`, `ListDisputes` and `ListReports` return 20 items, and `ListDisputes` and `ListReports` with page size 101 return 100 items
- **VERIFIED BY**: team-engagement `internal/store` `TestDefaultPageSizesPerList`

#### Scenario: Engagement SDK: Question page size is capped at 100
- **WHEN** `ListQuestionsByListing` is called over 150 questions with page size 0, 100 and 101
- **THEN** it returns 20, 100 and 100 items, and the total is 150 each time
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListQuestionsPageSizeClamped`

#### Scenario: Engagement SDK: Malformed review cursor is rejected
- **WHEN** `ListReviews` is called with cursor `abc`
- **THEN** the call returns `InvalidArgument` with message `invalid page cursor`
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListReviewsRejectsMalformedCursor`

#### Scenario: Engagement SDK: Malformed report cursor is rejected
- **WHEN** an admin calls `ListReports` with cursor `abc`, and then with cursor `-1`
- **THEN** both calls return `InvalidArgument` with message `invalid cursor`
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListReportsMalformedCursor`

#### Scenario: Engagement SDK: Malformed dispute cursor stays Internal
- **WHEN** an admin calls `ListDisputes` with cursor `%%%`
- **THEN** the call returns `Internal` with message `internal error` (today's answer, kept)
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListDisputesMalformedCursorStaysInternal`

#### Scenario: Engagement SDK: Questions page forward through every row
- **WHEN** `ListQuestionsByListing` is called over 250 questions with page size 100, then with the returned cursor, then with that call's returned cursor
- **THEN** the three pages hold 100, 100 and 50 questions with no row repeated or missing, the first two carry `next_cursor` `100` and `200`, the third carries an empty `next_cursor`, and the total is 250 each time
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListQuestionsPagesThroughAllRows`

#### Scenario: Engagement SDK: A question cursor at the end returns an empty page
- **WHEN** `ListQuestionsByListing` is called over 20 questions with cursor `20`
- **THEN** it returns OK with no questions, an empty `next_cursor` and total 20
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListQuestionsCursorAtEndIsEmpty`

#### Scenario: Engagement SDK: Malformed question cursor is rejected
- **WHEN** `ListQuestionsByListing` is called with cursor `abc`, and then with cursor `-1`
- **THEN** both calls return `InvalidArgument` with message `invalid page cursor`
- **VERIFIED BY**: team-engagement `internal/rpc` `TestListQuestionsRejectsMalformedCursor`
