@recsys @recommendations @destructive
Feature: A promoted model goes live as one generation (recsys-generation-publish)
  The recsys job publishes a promoted model under keys and a Qdrant collection scoped to its
  model_version, and only then moves the `item_als_vectors` alias and `recs:v1:serving`. The previous
  generation is kept for rollback, degenerate candidates are rejected before the metric gate, and
  team-ai serves the generation `recs:v1:serving` names.

  # Every scenario here rewrites the shared serving pointer, the alias and the registry, which every
  # other recommendation scenario reads, so the whole feature is @destructive (serial lane). The
  # real recsys image runs on governed dataset fixtures that include the scenario's buyer
  # (recsys_job_flow, live mode); recommendations are read through the gateway as that buyer.

  Scenario: Serving follows a promotion within seconds
    Given a buyer is logged in
    And a model has been promoted on the good dataset and the gateway reports it
    When a new model is promoted
    Then within 10 seconds the generation segment of a buyer's model_version through the gateway is the new model's version
