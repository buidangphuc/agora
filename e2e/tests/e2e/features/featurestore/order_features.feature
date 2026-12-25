@analytics @batch @integration
Feature: Paid orders become a user feature
  `python -m featurestore materialize` computes `paid_orders_30d` in `user_activity@v3` from the buyer
  column of `order_facts`, for buyers who agreed to personalisation. It runs here as the real job image on
  the stack network over the real analytics export, writing to Redis DB 3 (not DB 2, so the
  featurestore-materialization pointers are left alone). (feature-materialization)

  Scenario: A paid order becomes a user feature
    When a new buyer who agreed to personalisation views a listing and pays one order, the export cycle completes, and the materialisation job runs
    Then the online paid_orders_30d of that buyer under user_activity@v3 is 1
