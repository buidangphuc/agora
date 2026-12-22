@recsys @recommendations
Feature: One serving pointer decides the Redis lists and the Qdrant vectors (serving-switch-atomicity)
  team-ai names the Qdrant collection of the generation `recs:v1:serving` names, instead of reading the
  `item_als_vectors` alias that recsys moves a moment before the pointer. A crash between the two
  switches, or a lagging alias, can no longer mix generation N lists with generation N+1 vectors.

  # Every scenario but the last rewrites the shared serving pointer or aliases, so it is @destructive
  # (serial lane). Each generation's item collection gets a marker point (listing id
  # `ssa-marker-<model_version>`) identical to the seed listing's vector, so the generation a
  # similar-items answer was read from is unambiguous: the marker is the nearest neighbour.

  @destructive
  Scenario: A similar-items request reads the vectors of the serving generation
    Given a buyer is logged in
    And two models have been promoted
    And each generation's item collection holds a marker next to the seed listing
    When the buyer opens similar items for the seed listing
    Then the answer is read from the second model's collection
