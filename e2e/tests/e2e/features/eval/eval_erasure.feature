@eval @overlay_eval_labeling @needs_langfuse @eval_ops
Feature: UserErased deletes the user's eval data

  Scenario: EO-12 A buyer's data is deleted (Buyer data is deleted on erasure)
    Given a consenting buyer "buyer-1" owning a thumb, a behaviour label, a review item and a Langfuse human score
    When UserErased arrives for "buyer-1"
    Then within 60 seconds none of the buyer's labels, review items, text copies or snapshot rows exist
    And the Langfuse human scores on the buyer's traces are deleted
