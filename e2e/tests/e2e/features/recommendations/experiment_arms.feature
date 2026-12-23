@recommendations @ai @destructive
Feature: Recommendation responses name their experiment arm and serving path (recs-experiment-arms)
  The home feed evaluates the Flipt variant flag recs-home-feed-ranker with a salted hash of the caller's
  id, and every response's model_version reads <generation>/<tier>/<ranker>/<arm>.

  # Serial lane: the scenarios toggle the shared Flipt flag (restored disabled in teardown) and one
  # of them stops and restarts the flipt container.

  Scenario: The similarity arm changes the ranker segment
    Given the experiment flag is enabled with a 50/50 split
    When visitors are requested until one is assigned the similarity variant
    Then the ranker segment of that response is "similarity"
    And the tier segment of that response is one the default ladder produces
    When one anonymous visitor requests homepage recommendations 5 times through the gateway
    Then all 5 responses carry the same arm segment, control or similarity of recs-home-feed-ranker
    When 40 distinct anonymous visitors request homepage recommendations
    Then the responses contain both arm "recs-home-feed-ranker:control" and arm "recs-home-feed-ranker:similarity"
