@buyer
Feature: The buyer app buys what was clicked and says why the cart cannot buy
  OpenSpec change buyer-stop-harm. Listings, buyers and carts are created through the gateway and
  read back from it. The assistant runs in ai mock mode.

  @ai @needsModelserveOverlay
  Scenario: Assistant buy now checks out the card only
    Given a bsh buyer already has another listing in the cart
    And the assistant returns a bsh listing for its title word
    When the bsh buyer asks the assistant and buys that card
    Then the bsh checkout holds exactly one unit of that listing

  Scenario: A phone cart with nothing chosen says why and keeps the chat above its bar
    Given a bsh buyer already has another listing in the cart
    And the bsh browser is a phone
    When the bsh buyer opens the cart and unticks every line
    Then the bsh bar asks for a product above the disabled buy button
    And the bsh chat bubble stands above the bar
