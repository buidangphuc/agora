@recommendations @ai
Feature: Recommendation serving degrades, cold-starts and identifies itself (recs-serving-safeguards)
  team-ai answers Recommend even when its cache is down, cold-starts from the producer's popular
  list, stamps each response with the placement and a fresh request id, and ranks with online features.

  # Destructive scenarios stop the stack's Redis, rewrite serving / feature-store keys (saved and
  # restored exactly in teardown), or start throwaway containers. They run in the serial lane.

  @destructive
  Scenario: Recommendations survive a Redis outage
    Given a buyer is logged in
    When the Redis used by team-ai is stopped and a buyer requests homepage recommendations through the gateway
    Then the call succeeds with a model_version that starts with "serving-fallback/serving-fallback/"
