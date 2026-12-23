@buyer @order
Feature: Buyer order list - URL state, real data, badges and empty states
  OpenSpec change ui-phase-orders, /account/orders. Orders are seeded through the gateway
  as the logged-in buyer and the order's seller. (The status tab, reload, pagination and
  empty-tab scenarios live in frontend/orders_ui.feature.)

  Scenario: Order row shows the real shop name
    Given a d2 buyer has an order from a shop named "Cửa hàng Hoa Mai"
    When the d2 buyer opens the orders list
    Then the order row shows "Cửa hàng Hoa Mai" and not "Shop #"

  Scenario: Loading does not shift layout
    Given a d2 buyer has 3 orders from one shop
    When the d2 buyer opens the orders list from the cart while the list data is slow
    Then a tab bar and three order card skeletons show first and the content then replaces them without a layout shift
