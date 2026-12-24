@recsys @recommendations @destructive
Feature: The nightly recsys job is gated by the MLflow model registry (recsys-auto-train)
  The recsys job registers every candidate as a version of recsys-als in MLflow, lets the shared
  gate decide against the seeded champion, and publishes a new generation only when the candidate
  is promotable.

  # The scenario rewrites the shared serving pointer, the Qdrant aliases and the MLflow registry, so
  # the feature is @destructive (serial lane). Determinism (D13): it starts with a reset (delete the
  # recsys-* registered models, forget every generation), then seeds weak registry champions through the
  # library's seed. A module teardown republishes a real generation.

  Scenario: RAT-34 The nightly chain end to end on the stack
    Given the recsys serving state and the recsys registry are reset
    And weak champions are seeded for recsys-als, recsys-gbdt and recsys-two-tower
    And the stack's ranking events are seeded so that clicks depend on item price
    When the featurestore materialize and dataset jobs and then the recsys compose job run
    Then every job of the chain succeeds
    And each of recsys-als, recsys-gbdt and recsys-two-tower has a new version with a gate decision
