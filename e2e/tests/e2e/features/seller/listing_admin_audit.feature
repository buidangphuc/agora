@seller
Feature: Only the owner edits or deletes a listing
  Staff take a listing down through moderation; no account edits or deletes the listing of a seller
  (change moderation-rights).

  Scenario: Owner only: An admin cannot edit or delete the listing of a seller
    Given a seller owns a listing that the admin does not
    When the marketplace owner sends an update and a delete for that listing through the gateway
    Then both calls answer HTTP 403
    And the listing is unchanged
    And the audit log holds no event for the listing
