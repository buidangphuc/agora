@analytics @seller @integration
Feature: GetDemandForecast serves the nightly job output from Redis
  AnalyticsQueryService.GetDemandForecast reads exactly one key `fc:v1:seller:<seller_id>:<listing_id>`
  in Redis DB 3 and returns its points, model_version and generated_at unchanged, truncated to the
  requested horizon. A missing key is a cold start with no numbers, a faulty payload is UNAVAILABLE.
  The steps seed and remove only the keys they create. (analytics-forecast-serving)

  Scenario: A forecast key is served as written
    Given a seller whose listing has a forecast key of 14 days with model_version "seasonal_naive_v1" generated at 2026-11-13T02:45:00Z
    When the seller calls GetDemandForecast for that listing
    Then the response has the 14 stored daily forecasts, model_version "seasonal_naive_v1", generated_at 2026-11-13T02:45:00Z and is_cold_start false

  Scenario: A read stays within the latency budget
    Given a seller whose listing has a forecast key of 14 days with model_version "seasonal_naive_v1" generated at 2026-11-13T02:45:00Z
    When the seller calls GetDemandForecast for that listing 200 times in sequence
    Then the 95th percentile call latency is at most 30 ms
