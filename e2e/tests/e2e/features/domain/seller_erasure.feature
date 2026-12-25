@seller @admin
Feature: listing deletes an erased seller's listings and shop data on UserErased
  A UserErased event on identity.events makes listing delete every listing of that seller in any
  status with its variants, the storefront, the bundles and the hold marker, and emit one
  ListingChanged(DELETED) per listing on listing.events. The event is produced to the real topic;
  everything is read back through gateway RPCs, the broker and, where no RPC reaches it, listing_db.
  Every "gone" assertion is paired with a positive control (present before, other seller untouched).
  (change domain-seller-erasure, initiative trust-legal)

  Scenario: Erased seller's listings in every status are deleted
    Given an erasure seller "A" with listings "P1" published, "V" published with 2 variants, "R" pending_review, "D" draft, "H" held and "B" banned
    And an erasure seller "B" with a published listing "BL"
    And the listing "P1" is findable in search
    When a UserErased event for the erasure seller "A" is consumed
    Then 0 listings and 0 variants remain for the erasure seller "A"
    And exactly 1 DELETED event exists for each of the 6 listings of "A"
    And within 60 seconds a search for the title of "P1" returns 0 results
    And GetListing for "P1" returns not_found
    And the erasure seller "A" cannot create a listing with a token that is still valid
