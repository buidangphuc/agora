@promo
Feature: Buyers keep vouchers and admins clear finished ones
  A buyer saves a public voucher on /vouchers and uses it later. An admin deletes the voucher after it
  was stopped; it leaves both lists and the placed order keeps its discount.
  (changes saved-vouchers and platform-voucher-delete)

  Scenario: A buyer saves a voucher, uses it, and an admin deletes it
    Given a platform voucher worth 20000 off that can be saved
    And a buyer with a listing priced 300000 in the cart who opens the vouchers page
    When the buyer saves the voucher
    Then the voucher is in "Voucher của bạn" after a reload
    And the cart dialog offers the voucher under "Voucher của bạn"
    When the buyer places an order with the saved voucher
    And an admin stops the voucher and deletes it in the admin app
    Then the admin list no longer has the voucher
    And the vouchers page of the buyer no longer has the voucher
    And the placed order still shows a platform discount of 20000
    And audit holds one voucher.delete event for the voucher
