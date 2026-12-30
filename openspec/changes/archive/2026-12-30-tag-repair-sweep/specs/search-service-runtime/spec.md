## ADDED Requirements

### Requirement: The indexer sweeps pending tags on its own interval

The search indexer SHALL run the sweep of pending tags every `TAG_SWEEP_INTERVAL`, a positive Go duration that defaults to
1 minute and does not depend on `VECTOR_SWEEP_INTERVAL`. An invalid value SHALL stop the start with an error that names the key.

#### Scenario: The indexer sweeps pending tags on its interval
- **GIVEN** `TAG_SWEEP_INTERVAL` is unset, valid, or one of `soon`, `0s` and `-1m`
- **WHEN** the indexer starts
- **THEN** it sweeps every interval, 1 minute by default, and refuses an invalid value with an error that names the key
- **VERIFIED BY**: `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerSweepsPendingTagsOnItsInterval`, `contexts/catalog/search/internal/config/config_test.go` `TestTagSweepIntervalDefaultsAndRefusesInvalid`
