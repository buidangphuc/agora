## MODIFIED Requirements

### Requirement: Recommendations degrade instead of failing

When reading the cache or Qdrant fails, `Recommend` SHALL still answer `OK`. It SHALL return the serving generation's
popular list, or an empty list if that cannot be read either, with a `model_version` whose generation and tier segments are
`serving-fallback` (`serving-fallback/serving-fallback/similarity/<arm>`). It SHALL answer
`UNAVAILABLE` only when the vector collection does not match the producer's contract (a deployment error, not an
outage). Recommendations have no on/off flag: they are always served.

#### Scenario: Recommendations survive a Redis outage

- **WHEN** the Redis used by team-ai is stopped and a buyer requests homepage recommendations through the gateway
- **THEN** the call succeeds with a `model_version` that starts with `serving-fallback/serving-fallback/`
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/recommendations/serving_safeguards.feature` `Recommendations survive a Redis outage`

#### Scenario: An outage after a known generation still reports the fallback

- **GIVEN** team-ai has served generation g1 and then every Redis read fails
- **WHEN** a signed-in buyer requests homepage recommendations after the pointer memo expired
- **THEN** the call succeeds with no items and its generation and tier segments are `serving-fallback`, not g1
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_service.py` `test_an_outage_after_a_known_generation_reports_the_serving_fallback`

## ADDED Requirements

### Requirement: Serving cache logs carry no key and no user id

When a serving cache read fails or a cached value is malformed, team-ai SHALL log the kind of the key (`user`, `popular` or
`ranker`) and, for a failed read, the error type. It SHALL NOT log the key, the raw user id or the error text.

#### Scenario: A failed user list read logs no user id

- **WHEN** reading the precomputed list of user `u-123` fails, or its stored value is malformed
- **THEN** one warning names the kind `user` and no log line contains `u-123`
- **VERIFIED BY**: `team-ai/tests/unit/modules/recommendation/test_redis_adapters.py` `test_a_failed_user_list_read_logs_no_user_id`
