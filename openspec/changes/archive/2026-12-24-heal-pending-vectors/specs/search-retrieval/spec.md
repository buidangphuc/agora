## ADDED Requirements

### Requirement: Pending vectors are healed by a periodic sweep

The search indexer SHALL, every `VECTOR_SWEEP_INTERVAL` (a positive Go duration, default 1 minute), embed the title and
description of every live document with `vector_pending = true`, as the event path does, in pages of at most 100, and
SHALL write only `embedding` and `vector_pending = false`. The write SHALL apply only when the document has not changed
since it was read. A sweep SHALL stop after 5 failures in a row, and the next one SHALL continue after the last document
it tried. A failure SHALL NOT stop the indexer or write to a dead-letter topic, and a sweep SHALL log at most one line,
without listing text or user ids.

#### Scenario: A listing indexed during a model server outage becomes searchable by meaning
- **GIVEN** a published listing was indexed with `vector_pending = true` because the model server failed
- **WHEN** the model server answers again and the next sweep runs
- **THEN** its document holds the vector of its title and description with `vector_pending = false`, a semantic search finds it, and its version, `created_at`, stock and text are unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_ListingIndexedDuringAnOutageBecomesSearchable`

#### Scenario: An event that lands between the read and the write of a sweep wins
- **GIVEN** a sweep has read a pending listing
- **WHEN** an event changes its title before the sweep writes the vector
- **THEN** the sweep writes nothing, the listing stays pending with the new title, and the next sweep stores the vector of the new text
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_EventBetweenReadAndWriteWins`

#### Scenario: A sweep never touches a deleted listing
- **GIVEN** a sweep has read a pending listing
- **WHEN** the listing is deleted, or its document is removed, before the sweep writes the vector
- **THEN** the tombstone keeps its version and gets no vector, and no removed document is created again
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_TombstoneStaysATombstone`

#### Scenario: A sweep during an outage writes nothing and logs one line
- **GIVEN** 50 listings are pending and the model server is down
- **WHEN** three sweeps run
- **THEN** each stops after 5 failures in a row, writes no document and logs one line without listing text, and one sweep after the recovery heals all 50
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_ModelServerDownStopsEarlyWithOneLine`

#### Scenario: Listings that always fail do not block the others
- **GIVEN** more pending listings than one batch, of which more than 5 in a row always fail
- **WHEN** the sweep runs three times
- **THEN** every other listing is healed
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_FailingDocumentsDoNotBlockTheOthers`, `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_HealsMoreThanOneBatch`

#### Scenario: A sweep ends when the index still shows healed listings as pending
- **GIVEN** the index keeps returning listings that the sweep has already written
- **WHEN** one sweep runs
- **THEN** it embeds each listing once and returns
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_StaleReadsDoNotLoop`

#### Scenario: Two indexer replicas sweep the same listings
- **GIVEN** 125 pending listings
- **WHEN** two sweeps run at the same time
- **THEN** every listing holds the vector of its own text, its version is unchanged and none is pending
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_PagesThroughMoreThanOneBatchWithTwoReplicas`

#### Scenario: The indexer sweeps on its interval
- **GIVEN** `VECTOR_SWEEP_INTERVAL` is unset, valid, or one of `soon`, `0s` and `-1m`
- **WHEN** the indexer starts
- **THEN** it sweeps every interval, 1 minute by default, and refuses an invalid value with an error that names the key
- **VERIFIED BY**: `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerSweepsPendingVectorsOnItsInterval`, `contexts/catalog/search/internal/config/config_test.go` `TestVectorSweepIntervalDefaultsAndRefusesInvalid`
