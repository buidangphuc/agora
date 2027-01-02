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

  Scenario: A review is sent with a picture that is uploaded to the store
    Given a listing and a signed-in buyer with a completed order for it
    When the buyer reviews the order item with an uploaded picture and the comment "Ảnh thật của sản phẩm"
    Then a success toast "Đánh giá sản phẩm thành công!" shows and the review modal closes
    And the listing page shows that review with its picture loaded from the store
