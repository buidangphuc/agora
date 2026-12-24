# recs-serving-safeguards Specification

## Purpose
Defines how ai recommendation serving degrades instead of failing, cold-starts from the producer's popular list,
identifies each response for attribution, and uses online features.

## Requirements

### Requirement: Recommendations degrade instead of failing

When reading the cache or Qdrant fails, `Recommend` SHALL still answer `OK`. It SHALL return the serving generation's
popular list, or an empty list if that cannot be read either, with a `model_version` whose generation and tier segments are
`serving-fallback` (`serving-fallback/serving-fallback/similarity/<arm>`). It SHALL answer
`UNAVAILABLE` only when the vector collection does not match the producer's contract (a deployment error, not an
outage). Recommendations have no on/off flag: they are always served.

#### Scenario: Recommendations survive a Redis outage

- **WHEN** the Redis used by ai is stopped and a buyer requests homepage recommendations through the gateway
- **THEN** the call succeeds with a `model_version` that starts with `serving-fallback/serving-fallback/`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_recommend_servicer.py` `test_redis_down_answers_ok_with_the_serving_fallback_version`; `contexts/ai/ai/tests/unit/modules/recommendation/test_service.py` `test_an_outage_after_a_known_generation_reports_the_serving_fallback`; `contexts/ai/ai/tests/unit/modules/recommendation/test_service.py` `test_an_unreachable_redis_is_an_empty_ok_result`

#### Scenario: An outage after a known generation still reports the fallback

- **GIVEN** ai has served generation g1 and then every Redis read fails
- **WHEN** a signed-in buyer requests homepage recommendations after the pointer memo expired
- **THEN** the call succeeds with no items and its generation and tier segments are `serving-fallback`, not g1
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/recommendation/test_service.py` `test_an_outage_after_a_known_generation_reports_the_serving_fallback`

### Requirement: Cold start serves the producer's popular list

A user with no precomputed recommendations SHALL be served the serving generation's popular list, in the producer's
order. If the serving pointer is absent, the unscoped popular list SHALL be used. The list SHALL NOT be an arbitrary
sample of the vector collection.

#### Scenario: A new buyer gets the popular list

- **WHEN** the serving generation's popular list is L and a buyer with no recommendations of their own requests homepage
  recommendations
- **THEN** the returned listing ids are the first items of L, in L's order
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/recommendation/test_service.py` `test_retrieval_that_finds_nothing_falls_to_the_popular_list`

### Requirement: A recommendation response identifies itself for attribution

Every `RecommendResponse` SHALL carry the placement the server served (`placement_id`) and a new `request_id` minted for
that response. ai SHALL log one `recs.served` line per response with the request id, placement, model version, the
returned listing ids and whether it was a fallback. The storefront SHALL send the response's `request_id` as the
`impressionId` and its `placement_id` as the `placementId` on the impression and click beacons of that recommendation
row.

#### Scenario: Two calls get distinct request ids and the served placement

- **WHEN** a buyer requests homepage recommendations twice through the gateway
- **THEN** both responses have `placement_id` "home_feed" and two different non-empty `request_id`s, and ai logged a
  `recs.served` line for each
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_recommendation_servicer.py` `test_each_response_gets_its_own_request_id`

#### Scenario: Storefront beacons carry the server request id

- **WHEN** a buyer opens the homepage and its recommendation row is shown
- **THEN** the impression beacons of that row carry an `impressionId` equal to the `request_id` the storefront received,
  and `placementId` "home_feed"
- **VERIFIED BY**: `apps/buyer/src/features/home/listIds.test.tsx` `RecommendationsRow home_feed beacons carry the response request id`, `apps/buyer/src/lib/gateway/recommendations.test.ts` `forwards the caller id + context and hydrates ids into cards in rank order`, `contexts/ai/ai/tests/unit/transport/test_recommendation_servicer.py` `test_response_maps_items_rank_model_version_and_request_id`, `contexts/ai/ai/tests/unit/transport/test_recommendation_servicer.py` `test_context_maps_to_placement`

### Requirement: Ranking uses online features when present

When `RECS_FEATURESTORE_REDIS_URL` is set, ranking SHALL read each candidate's `item_popularity` features of the version
named by `fs:item_popularity:current`. Among candidates with equal model scores, a higher `ctr_7d` and then a higher
`favorites_current` SHALL rank first. Missing keys or a feature store error SHALL leave ranking as without features.

#### Scenario: Online features break a tie

- **WHEN** two candidates have equal model scores and only the second has `item_popularity` features with `ctr_7d` 0.5
- **THEN** the second ranks above the first in the response
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/recommendation/test_service.py` `test_online_features_reorder_the_fixed_weight_ranking`

### Requirement: Serving cache logs carry no key and no user id

When a serving cache read fails or a cached value is malformed, ai SHALL log the kind of the key (`user`, `popular` or
`ranker`) and, for a failed read, the error type. It SHALL NOT log the key, the raw user id or the error text.

#### Scenario: A failed user list read logs no user id

- **WHEN** reading the precomputed list of user `u-123` fails, or its stored value is malformed
- **THEN** one warning names the kind `user` and no log line contains `u-123`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/recommendation/test_redis_adapters.py` `test_a_failed_user_list_read_logs_no_user_id`
