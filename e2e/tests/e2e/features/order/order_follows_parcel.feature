@order
Feature: An order follows its parcel
  An order completes only after its parcel was delivered, by the buyer or by the timer, and a
  parcel that cannot be delivered ends a cash order (change order-follows-parcel). Staff move
  the parcel through the gateway.

  Background:
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"

  Scenario: Order follows parcel: A delivered order shows its delivery and completes by the timer
    Given "b1" has a Shipped order for 1 of "L"
    When staff deliver the parcel of the order for "b1"
    Then the order page of "b1" shows "Đã giao" in its timeline
    And the order read by "b1" is Completed

  Scenario: Order follows parcel: Three failed attempts end a cash order and bring the stock back
    Given "b1" has a Shipped order for 2 of "L"
    When staff fail every delivery attempt and bring the parcel back
    Then the order read by "b1" is Cancelled
    And the order of "b1" is cancelled because its parcel came back
    And the stock of "L" is back to 10

  Scenario: Order follows parcel: A seller cannot complete an order
    Given "b1" has a Shipped order for 1 of "L"
    When "sa" calls UpdateOrderStatus to Completed on the order
    Then the call fails with "permission_denied"
    And the order read by "sa" is Shipped
