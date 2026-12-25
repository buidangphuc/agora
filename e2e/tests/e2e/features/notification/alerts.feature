@buyer
Feature: Price-drop and back-in-stock alert subscriptions
  As a buyer, I can subscribe to price-drop and back-in-stock alerts on a
  listing and manage those subscriptions from the notifications center.

  Scenario: Back in stock after orders sold the listing out
    Given a buyer subscribed to a "back_in_stock" alert on a listing that orders then sell out
    When the seller restocks the sold-out listing through the gateway
    Then the buyer receives exactly one "back_in_stock" notification for that listing
