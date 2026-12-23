@seller
Feature: A bundle contains only valid listings of the caller
  ListingService.CreateBundle stores a bundle only for two to ten distinct, existing, variant-free
  listings owned by the caller, priced strictly between 0 and the sum of the parts. Foreign and
  unknown listing ids get one identical PERMISSION_DENIED answer. Bundles stored before these rules
  stay readable. (domain-bundle-integrity)

  Scenario: A seller bundles their own listings
    Given a seller owns published listings priced 100000 and 50000
    When the seller creates a bundle of "own1, own2" priced 120000
    Then the bundle call succeeds
    And the bundle belongs to the seller and lists "own1, own2" in that order
    And GetBundle returns the created bundle

  Scenario: Another seller's listing is refused
    Given a seller owns published listings priced 100000 and 50000
    And another seller owns a published listing priced 70000
    When the seller creates a bundle of "own1, foreign" priced 120000
    Then the bundle call fails with PERMISSION_DENIED
    And the seller has no stored bundle
