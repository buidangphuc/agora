@eval @overlay_eval_labeling @needs_langfuse @eval_covert
Feature: Moderator review items come from guard failures

  Scenario: ER-01 A guard_fail trace becomes a review item (Guard-failed trace becomes a review item)
    Given 1 guard-failed real trace is snapshotted
    Then within 30 seconds "admin-root" lists a pending review item for that trace
