@analytics @batch
Feature: The nightly forecast job writes honest per-listing demand forecasts to Redis
  `python -m forecast run` reads order_facts.parquet from the warehouse export, forecasts 14 days of
  demand per listing and writes `fc:v1:seller:<seller_id>:<listing_id>` plus `fc:v1:meta` to Redis DB 3.
  It runs here as the real job image on the stack network, over the real analytics export after a paid
  order has been exported (one export cycle is waited out: 15 s in an env, 300 s on plain compose).
  (forecast-nightly-job / demand-forecast-job)

  Scenario: A label never overstates the model
    Given a paid order has reached the analytics export
    When the forecast job runs over the analytics export with AS_OF 09:45 tomorrow in Vietnam
    Then fc:v1:meta has status ok and the paid order's listings each have a key
    And every fc:v1 payload carries lgbm_quantile_v1 only if the meta wape is lower than baseline_wape
