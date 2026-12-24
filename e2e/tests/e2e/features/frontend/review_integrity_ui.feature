@buyer
Feature: Review integrity in the browser (frontend-review-integrity)
  Reviews come only from a completed order: the PDP has no write button, only a hint to the
  orders page. Orders are completed through the gateway, and every assertion is on the rendered
  page or on stored reviews.

  Scenario: Review from a completed order still works
    Given a listing and a signed-in buyer with a completed order for it
    When the buyer reviews the order item with 5 stars and the comment "Giao nhanh, đúng mô tả"
    Then a success toast "Đánh giá sản phẩm thành công!" shows and the review modal closes
    And the listing page shows that review with the verified purchase badge and no write-review button

  Scenario: Duplicate review shown end to end
    Given a listing and a signed-in buyer with a completed order for it
    And the buyer already reviewed that order item through the API
    When the buyer reviews the order item with 4 stars and the comment "Đánh giá lần hai"
    Then the review modal stays open showing "Bạn đã đánh giá sản phẩm này cho đơn hàng này."
    And only one review by the buyer is stored for the listing
