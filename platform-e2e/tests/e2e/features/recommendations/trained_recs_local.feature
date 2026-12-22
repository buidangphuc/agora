@recsys @recommendations
Feature: The local stack trains on its own events and serves the result (serve-trained-recs-locally)
  team-analytics exports its tracking events to Parquet, the recsys job trains on them and fills Qdrant and
  Redis, and team-ai serves the generation by listing id. The evaluation of a training run never scores a
  model on the pairs it trained on, and never compares numbers from different evaluation protocols.

  # The export scenarios run the REAL team-analytics image as a throwaway container on the stack network, with
  # its own warehouse directory and its own Kafka consumer groups (it never takes events from the stack's
  # consumer), so they do not wait for the stack's 300 s interval or touch its volume. The evaluation scenarios
  # run the real platform-recsys image in a per-worker namespace (recsys_job_flow).

  @needsBuyer
  Scenario: Home page shows trained recommendations
    Given a buyer is logged in
    And the training job has published a generation from the stack's tracking events
    When I navigate to the "home" page
    Then the "Gợi ý cho bạn" row shows cards for listings of that trained generation
