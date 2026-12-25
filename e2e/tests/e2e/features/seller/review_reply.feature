@seller
Feature: Seller replies to a review (review-seller-reply)
  The seller of a listing answers a review once on the reviews page of the listing. Buyers read the
  answer on the product page. The review comes from a completed order through the gateway.

  Scenario: Seller reply: The product page shows the reply
    Given a listing whose seller has a review of 2 stars "Giao hàng chậm"
    When the seller replies "Gọi shop 0912345678 nhé" on the reviews page of the listing
    Then the reply is refused because of its text
    When the seller replies "Shop xin lỗi bạn vì giao chậm" on the reviews page of the listing
    Then the reviews page shows the reply and offers no second one
    And a second reply through the gateway is refused as already existing
    When a guest opens the product page of that listing
    Then the review "Giao hàng chậm" shows the reply of the shop
