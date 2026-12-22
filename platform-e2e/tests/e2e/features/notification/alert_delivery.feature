@buyer
Feature: Alert notification delivery
  As a subscribed buyer, when the seller lowers the price or restocks the item,
  I receive the corresponding notification in my notifications center.

  # Drives the real async flow: team-notification diffs each ListingChanged
  # snapshot against the last-seen price/stock, so events must arrive in order.

  Scenario: Price-drop notification after the seller lowers the price
    Given a buyer subscribed to a "price_drop" alert on a seeded listing
    When the seller lowers the listing price
    Then a "price_drop" notification appears in the notifications center
