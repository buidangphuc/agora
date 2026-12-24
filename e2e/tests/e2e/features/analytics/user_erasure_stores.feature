@analytics @integration
Feature: A UserErased event erases the ML and serving stores and the local stack wires every consumer
  recsys (`python -m recsys.erasure`), featurestore (`materialize`) and ai (an
  erasure addon) act on `identity.events/UserErased` with their own consumer groups and DLQs
  (identity.events.recsys.dlq, identity.events.ai.dlq). Serving keys live in the stack Redis
  (AUE_REDIS_DB, default 0) and Qdrant (collections user_als_vectors__*); the featurestore job is the
  real image. Groups default to recsys.erasure and ai.user-erasure. The Redis keys, the Qdrant
  vector and the chat session are seeded in the stores, because no gateway RPC creates them.
  (analytics-user-erasure / ml-stores-erasure)

  Scenario: AUE-33 End to end across the stores
    Given a seller "S" with listings "L1", "L2" and "L3"
    And a buyer "U"
    And "U" has 5 tracking views of "L1" in the warehouse
    And "U" has a paid order of "L1", "L2" and "L3" in the warehouse
    And the Parquet export files contain the id of "U"
    And the seeded user "U" also has recommendation keys, a Qdrant vector, featurestore keys and a chat session
    When a UserErased event for the seeded user "U" is produced
    And after one export cycle the Parquet files hold no id of "U"
    And the materialize job runs
    Then the warehouse, Parquet files, Redis and Qdrant contain zero occurrences of the id of "U"
    And the three erasure DLQ topics hold zero records for that event
    And both featurestore keys of "U" are gone and no featurestore key has an erased entity
    And the parity check passes
