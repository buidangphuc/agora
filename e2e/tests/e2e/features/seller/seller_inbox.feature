@seller @notification @order
Feature: The seller reads the notices of the shop in the seller app
  (change feedback-in-apps)

  Scenario: Seller inbox: A seller hears of a cancel in the seller app
    Given "b1" has paid an order of the shop
    When "b1" cancels the paid order
    And the seller opens "Thông báo" in the seller app
    Then the seller finds one new order and one cancel that names the order
    And the inbox of "b1" has no notice about the own cancel
