@notification @chat
Feature: Chat delivery survives faults and failed writes publish nothing
  notification-delivery-hardening: team-chat writes chat.events through an outbox,
  team-notification keeps its dedupe ledger in Postgres, and a chat notification is still
  created when the sender-name lookup fails.

  # Stops the shared redpanda container: serial lane only. The seller's reply is stored
  # while the relayer cannot publish; after Kafka returns the outbox relays it once.
  @destructive @needsBuyer @needsSeller @needsListing @needsAddress @needsOrder
  Scenario: A message sent while Kafka is down is still delivered
    Given the buyer who placed the order is logged in
    And an order has been placed and is pending fulfillment
    When the buyer sends a chat inquiry to the seller regarding the order
    And Kafka is stopped
    And the seller replies to the buyer inquiry
    Then the buyer sees the seller's reply in the conversation thread
    When Kafka is started again
    Then the buyer receives exactly one chat notification for the seller's reply
