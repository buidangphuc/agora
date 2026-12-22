@recsys @recommendations @batch
Feature: ML recsys changes run end to end (add-recsys-nearline-signals, add-recsys-drift-monitoring, wire-two-tower-batch-pipeline)
  The real platform-recsys job image runs against the stack in an isolated namespace (a dedicated Redis DB and
  Qdrant collections, see mlr_job_flow). Nearline scenarios feed it through the gateway edge (POST /api/track ->
  analytics.events -> `python -m recsys.nearline`). Needs the rebuilt platform-recsys image.

  Scenario: User recent views update nearline signals
    Given a buyer is logged in
    When the buyer views two listings in one session and the nearline consumer drains the topic
    Then the nearline layer records the second listing then the first in the buyer's recent items list in Redis
    And the category affinities of both listings are incremented
