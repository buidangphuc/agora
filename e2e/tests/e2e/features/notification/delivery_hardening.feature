@notification @chat
Feature: Notification delivery hardening
  Chat notifications name the sender, and notification keeps its state in
  Postgres, so a restart neither loses the price baseline nor re-notifies.

  # chat publishes chat.events through its outbox with the thread's seller_id;
  # notification names the sender via listing (shop) or identity (user).
  @buyer @seller @needsBuyer @needsSeller @needsListing @needsAddress @needsOrder
  Scenario: A seller reply names the shop
    Given the seller sets the shop display name to "Nhà Sách An Nhiên"
    And the buyer who placed the order is logged in
    And an order has been placed and is pending fulfillment
    When the buyer sends a chat inquiry to the seller regarding the order
    And the seller replies to the buyer inquiry
    Then the buyer's chat notification title contains "Nhà Sách An Nhiên"
