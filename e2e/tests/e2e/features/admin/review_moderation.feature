@admin
Feature: Review moderation in the admin app (admin-review-moderation)
  An admin reaches the reviews of a reported listing from the cases inbox and hides one with a reason.
  The buyer sees the outcome on the product page. Reviews come from completed orders and the report
  from a buyer, all through the gateway.

  Scenario: Review moderation: An admin hides a review of a reported listing
    Given a listing with verified reviews of 5, 3 and 1 stars
    And a buyer has reported that listing
    And the seeded admin is signed in
    When the admin follows "Xem đánh giá" from the report of that listing
    Then the admin page lists the 3 reviews of that listing
    When the admin hides the review "Review 1 sao" with the reason "Spam quảng cáo"
    Then the hidden review leaves the admin list and 2 reviews remain
    And the hidden review is no longer returned by the reviews API
    And the audit log holds one "review.hide" event by the admin with the reason "Spam quảng cáo"
    When a guest opens that listing page
    Then the page shows the other 2 reviews and an average of "4.0"
    When the admin opens that listing page
    Then the 2 reviews are listed without a hide control

  Scenario: Review moderation: An admin shows a hidden review again
    Given a listing with verified reviews of 5, 3 and 1 stars
    And a buyer has reported that listing
    And the seeded admin is signed in
    When the admin follows "Xem đánh giá" from the report of that listing
    And the admin hides the review "Review 1 sao" with the reason "Spam quảng cáo"
    And the admin shows that review again from "Đã ẩn" with the reason "Ẩn nhầm"
    Then no hidden review is left in the admin list
    And the audit log holds one "review.unhide" event by the admin with the reason "Ẩn nhầm"
    When a guest opens that listing page
    Then the page shows all 3 reviews and an average of "3.0"
