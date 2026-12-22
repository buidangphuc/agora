@analytics @batch @integration
Feature: Paid orders become a user feature
  `python -m featurestore materialize` computes `paid_orders_30d` in `user_activity@v2` from the buyer
  column of `order_facts`. It runs here as the real job image on the stack network, writing to Redis DB 3
  (not DB 2, so the featurestore-materialization pointers are left alone). The first scenario uses the
  real analytics export; the others feed the same image synthetic order lines so the 30-day window,
  the order count and the missing buyer can be set exactly.
  (order-facts-buyer / feature-materialization)

  Scenario: A paid order becomes a user feature
    When a new buyer pays one order, the export cycle completes, and the materialisation job runs
    Then the online paid_orders_30d of that buyer under user_activity@v2 is 1, and that buyer has a row although they posted no tracking event
