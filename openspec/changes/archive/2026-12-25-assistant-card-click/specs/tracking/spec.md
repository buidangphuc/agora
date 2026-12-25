## ADDED Requirements

### Requirement: The exported assistant card events are a contract

`analytics` SHALL keep `internal/export/testdata/assistant_cards.parquet`, a `tracking_events.parquet` written by its own export from impressions and clicks of assistant cards. Its columns and rows, except `ingested_at`, SHALL equal a fresh export of the same events, so a change of the export fails a test until the file is written again and `eval`, which reads the file in its own test, is checked against it. The erasure of a user SHALL cover their card clicks like every other tracking row.

#### Scenario: The exported assistant cards equal the contract file
- **WHEN** the impressions and clicks of the contract are decoded, stored and exported, with one click delivered twice
- **THEN** the export has the columns and rows of the contract file, and the click delivered twice is there once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/assistant_cards_contract_test.go` `TestAssistantCardsAreExportedAsEvalReadsThem`

#### Scenario: An erased buyer leaves the exported card clicks
- **WHEN** a buyer with a card click is erased and a late click of the same buyer arrives
- **THEN** the next export holds both clicks without the user id, session id and visitor id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/export/assistant_cards_contract_test.go` `TestAnErasedBuyerLeavesTheExportedCardClicks`
