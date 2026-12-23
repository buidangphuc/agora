## MODIFIED Requirements

### Requirement: Serving reads the serving generation

team-ai SHALL read recommendations from the keys of the generation named by `recs:v1:serving`, caching the pointer for at
most 5 seconds, and SHALL query Qdrant in the collection of that same generation
(`<RECS_QDRANT_COLLECTION>__<generation>`), never through the alias, so one pointer read decides both stores. The
generation SHALL be fixed once per request: the lists and the vectors of one request belong to one generation. When
`recs:v1:serving` is absent it SHALL read the unscoped v1 keys and the alias collection as before. When the pointer cannot
be read it SHALL keep the last known generation until a read succeeds; with none known the pointer counts as absent. The first segment of the
reported `model_version` (`<generation>/<tier>/<ranker>/<arm>`) SHALL be the serving generation.

#### Scenario: Serving follows a promotion within seconds

- **WHEN** a new model is promoted
- **THEN** within 10 seconds the generation segment of a buyer's `model_version` through the gateway is the new model's version
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/recommendations/generation_publish.feature` `Serving follows a promotion within seconds`

#### Scenario: A similar-items request reads the vectors of the serving generation

- **WHEN** two models have been promoted and a buyer opens similar items for a listing
- **THEN** the returned listings are the nearest neighbours in the second model's collection

#### Scenario: An alias ahead of the pointer does not change what is served

- **WHEN** the item alias is moved to the second model's collection while `recs:v1:serving` still names the first
  (a publish that crashed between the two switches)
- **THEN** similar items through the gateway are the nearest neighbours in the first model's collection
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_service.py` `test_the_request_uses_one_generation_for_lists_and_collection`

#### Scenario: An alias behind the pointer does not change what is served

- **WHEN** `recs:v1:serving` names the second model while the item alias still points at the first model's collection
- **THEN** similar items through the gateway are the nearest neighbours in the second model's collection
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_service.py` `test_the_request_uses_one_generation_for_lists_and_collection`

#### Scenario: Without a pointer the alias is used

- **WHEN** `recs:v1:serving` is absent and the item alias points at a generation's collection
- **THEN** similar items through the gateway are the nearest neighbours in the alias's collection
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_qdrant_adapter.py` `test_similar_without_a_generation_reads_the_bare_collection_name`

#### Scenario: An unreadable pointer keeps the last known generation

- **GIVEN** team-ai has served generation g1
- **WHEN** reading `recs:v1:serving` fails after the pointer memo expired
- **THEN** similar items are read from g1's collection and reported as g1, and the next successful read is followed again
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_redis_adapters.py` `test_a_pointer_read_error_keeps_the_last_known_generation`, `team-ai/tests/unit/modules/recommendation/test_service.py` `test_similar_items_stay_on_the_last_known_generation_in_an_outage`
