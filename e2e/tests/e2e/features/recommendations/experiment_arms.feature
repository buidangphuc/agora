@recommendations @ai @destructive
Feature: Recommendation responses name their experiment arm and serving path (recs-experiment-arms)
  The home feed evaluates the Flipt variant flag recs-home-feed-ranker with a salted hash of the caller's
  id, and every response's model_version reads <generation>/<tier>/<ranker>/<arm>.

  # Serial lane: the scenario toggles the shared Flipt flag (restored disabled in teardown).

  Scenario: The similarity arm changes the ranker segment
    Given the experiment flag is enabled with a 50/50 split
    When anonymous visitors request homepage recommendations until both variants are assigned
    Then the responses contain both arm "recs-home-feed-ranker:control" and arm "recs-home-feed-ranker:similarity"
    And the ranker segment of the similarity response is "similarity"
    And the tier segment of the similarity response is one the default ladder produces
