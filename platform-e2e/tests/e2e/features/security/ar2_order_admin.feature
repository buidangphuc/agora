@order
Feature: Admin order operations need the order.admin scope
  team-identity issues order.admin to the admin role only. team-order requires it, together with
  admin, for ForceFailSaga, and recognises an admin on its other order RPCs by order.admin alone.
  Tokens without it are signed with the local dev identity key. Change: authz-residuals-2
  (auth, order-read-access). Needs the rebuilt team-identity and team-order images.

  Scenario: The admin can still read another user's saga
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    And the seeded admin for the order-scope checks
    When the seeded admin calls GetSagaState on the order
    Then the saga response is for that order
