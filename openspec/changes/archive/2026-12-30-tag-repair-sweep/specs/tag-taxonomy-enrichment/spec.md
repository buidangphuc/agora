## ADDED Requirements

### Requirement: Pending tags are healed by a periodic sweep

The search indexer SHALL periodically classify every live document with `tags_pending = true` from its stored title,
description, category and variants, in pages of at most 100, and SHALL write only the tags, their names, the attributes of
the stored variants and `tags_pending = false`. Attributes that come from the variant options SHALL stay as they are; every
other attribute SHALL come from the new classification. The write SHALL apply only when the document has not changed since
it was read. A sweep SHALL stop after 5 failures in a row, and the next one SHALL continue after the last document it tried.
A failure SHALL NOT stop the indexer or write to a dead-letter topic, and a sweep SHALL log at most one line, without
listing text or user ids.

#### Scenario: A listing indexed during an AI outage gets its tags without a new event
- **GIVEN** a published listing with two variants was indexed with `tags_pending = true` because the tag classifier failed
- **WHEN** the classifier answers again and the next sweep runs
- **THEN** a tag filter and a classified variant filter find it, `tags_pending` is false, its colours and sizes are kept, and its version, `created_at`, stock, text and variant prices are unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_ListingIndexedDuringAnOutageGetsItsTags`

#### Scenario: A listing event that lands between the read and the write of a tag sweep wins
- **GIVEN** a tag sweep has read a listing with pending tags
- **WHEN** an event changes its title before the sweep writes the tags
- **THEN** the sweep writes nothing, the listing stays pending with the new title, and the next sweep stores the tags of the new text
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_EventBetweenReadAndWriteWins`

#### Scenario: A stock change survives a tag sweep
- **GIVEN** a listing with pending tags
- **WHEN** a variant sells out between the read and the write of a tag sweep, and an older stock event arrives after the next one
- **THEN** the variant gets its tags and stays sold out
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_StockChangeWins`

#### Scenario: A tag sweep never touches a deleted listing
- **GIVEN** a tag sweep has read a listing with pending tags
- **WHEN** the listing is deleted, or its document is removed, before the sweep writes the tags
- **THEN** the tombstone keeps its version and gets no tags, and no removed document is created again
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_TombstoneStaysATombstone`

#### Scenario: A tag sweep during an outage writes nothing and logs one line
- **GIVEN** 50 listings have pending tags and the classifier is down
- **WHEN** three tag sweeps run
- **THEN** each stops after 5 failures in a row, writes no document and logs one line without listing text, and one sweep after the recovery heals all 50
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_ClassifierDownStopsEarlyWithOneLine`

#### Scenario: Listings that cannot be classified do not block the others
- **GIVEN** more listings with pending tags than one batch, of which more than 5 in a row always fail
- **WHEN** the tag sweep runs three times
- **THEN** every other listing is healed
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_FailingDocumentsDoNotBlockTheOthers`

#### Scenario: A tag sweep ends when the index still shows healed listings as pending
- **GIVEN** the index keeps returning listings that the tag sweep has already written
- **WHEN** one tag sweep runs
- **THEN** it classifies each listing once and returns
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_StaleReadsDoNotLoop`
