## ADDED Requirements

### Requirement: Card clicks are read from the tracking export of analytics

The behaviour pull SHALL read only `tracking_events.parquet` in `EVAL_ANALYTICS_EXPORT_DIR`, and only its columns `event_type`, `principal_id`, `placement_id` and `impression_id`; a file without one of them SHALL fail the pull with the name of the column. A row with `event_type` `impression` and `placement_id` `assistant.suggestions` is an impression of a reply, and one with `event_type` `click` and that placement is a card click. An `add_to_cart` row counts when it carries the `impression_id` of a reply. Every other row SHALL be ignored. A reply SHALL count at most one click, whatever the number of its click rows. A folder without the file SHALL yield no event and no error.

#### Scenario: The file that analytics exports yields the card clicks
- **WHEN** the pull runs on the file written by the export of `analytics`, with two clicks on the cards of one reply, one reply without a click and one reply whose listing was clicked in another list
- **THEN** only the first reply has a PASS label, and the day counts 3 impressions and 1 card click
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/export_contract_test.go` `TestTheFileThatAnalyticsExportsYieldsTheCardClicks`

#### Scenario: A click outside an assistant answer does not count
- **WHEN** the export holds a click with the placement of another list, or with none, and the id of a reply
- **THEN** no card click is read
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestOnlyCardsOfAnAnswerCount`

#### Scenario: An export without clicks still reads
- **WHEN** the export holds impressions and views but no click
- **THEN** the impressions are read and the pull has no error
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestAnExportWithoutClicksStillReads`

#### Scenario: The other files of the export are not read
- **WHEN** the folder also holds `tracking_events_resolved.parquet`, `order_facts.parquet` and a half-written `.tmp` file
- **THEN** each event is read once, from `tracking_events.parquet`
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestOnlyTheTrackingFileOfTheFolderIsRead`
