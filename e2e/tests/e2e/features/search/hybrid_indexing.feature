@search @hybrid @needsModelserveOverlay
Feature: Hybrid retrieval index-time vectors
  The indexer vectorizes listings through the model server and fails open. The read-model document
  is read straight from OpenSearch (the same `_doc` reader the tombstone scenarios use) because the
  gateway does not expose vectors. Change add-hybrid-retrieval-platform, spec search-retrieval.

  Scenario: Published listing receives embedding at index time
    When a seller publishes a listing with a unique title through the gateway
    Then the read-model document holds a 384 dimension embedding that is the model server's vector of its text
    And the document is not marked vector_pending

  @destructive @slow
  Scenario: Replaying listing events generates dense embeddings
    Given a published listing whose read-model document is embedded
    When a second indexer with a new consumer group replays listing.events onto a new index
    Then the new index holds that listing with its text and a 384 dimension embedding
