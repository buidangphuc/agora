@eval @eval_covert
Feature: Moderator review items come from guard failures

  Scenario: ER-01 A guard_fail trace becomes a review item (Guard-failed trace becomes a review item)
    Given 1 guard-failed real trace is snapshotted
    Then within 30 seconds "admin-root" lists a pending review item for that trace

  Scenario: ER-03 Approve and reject map to pass and fail (Approve and reject map to pass and fail)
    Given 2 guard-failed real traces are snapshotted
    When "admin-root" resolves the review item of trace 1 with PASS and reason ""
    And "admin-root" resolves the review item of trace 2 with FAIL and reason "wrong price"
    Then the stored labels are PASS for trace 1 and FAIL for trace 2 with source moderator_review
    And neither review item is pending any more

  Scenario: ER-23 A review item exposes no guard information (Review items expose no guard information)
    Given 1 guard-failed real trace of feature "stock" and arm "B" is snapshotted
    Then within 30 seconds "admin-root" lists a pending review item for that trace
    And each listed review item has exactly the fields itemId, question, answer, cards and createdAt
    And every listed review card has exactly the fields title, price, currency and imageUrl
    And the serialized listing contains none of "guard_fail", "feature:stock", "arm:B" and the trace id

  Scenario Outline: ER-24 A FAIL resolution needs a bounded reason (FAIL resolution needs a bounded reason)
    Given 1 guard-failed real trace is snapshotted
    When "admin-root" resolves the review item of trace 1 with the invalid case "<case>"
    Then the call fails with INVALID_ARGUMENT
    And the review item of trace 1 is still pending
    When "admin-root" resolves the review item of trace 1 with FAIL and a reason of 2000 characters
    Then the call succeeds

    Examples:
      | case             |
      | empty_reason     |
      | reason_2001      |
      | unspecified      |

  Scenario: ER-25 Review listing pages (Review listing pages)
    Given 150 guard-failed real traces are snapshotted
    Then within 120 seconds "admin-root" can list 150 pending review items
    When "admin-root" lists review items with page size 100
    Then the review page holds 100 items and a next page token
    When "admin-root" lists the next review page with page size 100
    Then the review page holds 50 items and no next page token
    And no review item repeats across the two pages
    When "admin-root" lists review items with page size 101
    Then the call fails with INVALID_ARGUMENT

  Scenario: ER-04 A resolved item cannot be resolved again (Resolved item cannot be resolved again)
    Given 1 guard-failed real trace is snapshotted
    When "admin-root" resolves the review item of trace 1 with PASS and reason ""
    And "admin-root" resolves the review item of trace 1 with FAIL and reason "changed my mind"
    Then the call fails with FAILED_PRECONDITION
    And exactly one review label is stored and it is PASS

  Scenario: ER-05 Unknown item is not found (Unknown item is not found)
    When "admin-root" resolves an unknown review item with PASS
    Then the call fails with NOT_FOUND

  Scenario Outline: ER-06 Review items need eval.admin (Review items need eval.admin)
    When "<who>" lists review items with page size 10
    Then the call fails with PERMISSION_DENIED
    When "<who>" resolves an unknown review item with PASS
    Then the call fails with PERMISSION_DENIED

    Examples:
      | who       |
      | labeler-1 |
      | buyer-1   |
