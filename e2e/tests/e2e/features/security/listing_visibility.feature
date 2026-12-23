Feature: Unpublished listings are private to their seller
  Drafts must not leak through listing reads or search. Probed through the gateway
  with two real users (a seller who owns the draft, a buyer who does not).

  @search
  Scenario: Search hides drafts by default
    Given a seller with a draft and a published listing sharing a unique title token
    And no one is logged in
    When the published listing is indexed in search
    And the client searches for the unique title token
    Then the search returns the published listing
    And the search returns no hit for the draft
    And the owner can find the draft by asking for their own drafts
    When the seller reads that draft through GetListing
    Then the gateway answers HTTP 200
    And the returned listing has status draft
