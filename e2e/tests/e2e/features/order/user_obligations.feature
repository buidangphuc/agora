@order
Feature: GetUserObligations counts a user's open orders and returns for the identity service
  OrderService.GetUserObligations is service-only (scope order.internal.read) and not routed at
  the gateway. It is called from the stack network with a service principal; seeding goes through
  the gateway. (change commerce-user-erasure)

  Scenario: OBL-1 Open orders and returns are counted
    Given a seller "S" with a stocked listing "L"
    And a user "U" who is both a buyer and a seller with a stocked listing "LU"
    And a buyer "B"
    And "U" is buyer of 2 pending orders of "L"
    And "U" is buyer of 1 shipped order of "L"
    And "U" is seller of 1 paid order of "LU" bought by "B"
    And "U" has a pending return on its shipped order
    When the identity service calls GetUserObligations for "U"
    Then the obligations are open buyer orders 3, open seller orders 1, open returns 1

  Scenario: Return endings: A closed cash-on-delivery return is no obligation of either party
    Given a seller "V" with a stocked listing "L"
    And a buyer "U"
    And "U" is buyer of 1 shipped order of "L"
    And "U" has a pending return on its shipped order
    When "V" moves the return of "U" to APPROVED
    Then the identity service counts 0 open returns for "U"
    And the identity service counts 1 open returns for "V"
    When "V" moves the return of "U" to SETTLED_OUTSIDE
    Then the identity service counts 0 open returns for "U"
    And the identity service counts 0 open returns for "V"
