@eval @eval_ops
Feature: UserErased deletes the user's eval data

  Scenario: EO-12 A buyer's data is deleted (Buyer data is deleted on erasure)
    Given a consenting buyer "buyer-1" owning a thumb, a behaviour label, a review item and a Langfuse human score
    When UserErased arrives for "buyer-1"
    Then within 60 seconds none of the buyer's labels, review items, text copies or snapshot rows exist
    And the Langfuse human scores on the buyer's traces are deleted

  Scenario: EO-15 An erased labeller loses attribution (Erased labeller loses attribution)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=10 audience=SYNTHETIC features=price
    And "labeler-1" drains every task of the queue as "one"
    And "labeler-2" drains every task of the queue as "two"
    When UserErased arrives for "labeler-1"
    And UserErased arrives for "labeler-2"
    Then within 60 seconds the 20 labels remain with two distinct tombstones as labeller
    And no tombstone equals a labeller id or a recomputable pseudonym
