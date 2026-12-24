@analytics @batch
Feature: The nightly forecast job writes honest per-listing demand forecasts to Redis
  `python -m forecast run` reads order_facts.parquet from the warehouse export, forecasts 14 days of
  demand per listing and writes `fc:v1:seller:<seller_id>:<listing_id>` plus `fc:v1:meta` to Redis DB 3.
  It runs here as the real job image on the stack network. Scenarios that need a controlled history
  (30 days, 5 days, zero rows, no file) give the image a synthetic export with AS_OF 2026-11-10T02:45:00Z;
  the label-honesty scenario runs over the real analytics export after a paid order has been exported
  (the 300 s export cycle is waited out once). The compose and CronJob scenarios are static.
  (forecast-nightly-job / demand-forecast-job)

  Scenario: A listing with history gets a 14-day key
    Given a listing with 30 days of paid lines before 2026-11-10
    When the forecast job runs with AS_OF 2026-11-10T02:45:00Z
    Then the job exits with code 0
    And Redis holds the listing key with 14 daily forecasts dated 2026-11-10 to 2026-11-23, each with 0 <= p10 <= p50 <= p90

  Scenario: A label never overstates the model
    Given a paid order has reached the analytics export
    When the forecast job runs over the analytics export with AS_OF 09:45 tomorrow in Vietnam
    Then fc:v1:meta has status ok and the paid order's listings each have a key
    And every fc:v1 payload carries lgbm_quantile_v1 only if the meta wape is lower than baseline_wape
