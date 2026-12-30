# order-shop-link Specification

## Purpose
The shop on a cart line and on an order, taken from the listing.

## Requirements

### Requirement: A cart line names the shop of its listing

`order` SHALL store on a cart line the `shop_id` of the listing it reads when the line is added, also through a bundle, SHALL not keep an older value and SHALL refresh it on a repeated add and SHALL return it as `CartItem.shop_id`.

#### Scenario: Order shop: The cart names the shop
- **WHEN** a buyer adds a product and a bundle
- **THEN** every cart line carries the shop of its listing, and an earlier value is no longer kept
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/shop_id_test.go` `TestCartLinesNameTheShop`

### Requirement: An order names the shop that sells

`order` SHALL store on an order the `shop_id` of the listing read at checkout, falling back to the cart line, and SHALL return it as `Order.shop_id`. It SHALL NOT call `shop`. Orders SHALL stay split by `seller_id`. An order placed before this change has an empty `shop_id`.

#### Scenario: Order shop: Two sellers give two orders
- **WHEN** a buyer checks out products of two sellers
- **THEN** there are two orders, each with the shop of its seller, when read by id and in the list
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/shop_id_test.go` `TestOrdersOfTwoSellersNameTheirShops`

#### Scenario: Order shop: A line stored before the change
- **WHEN** a buyer checks out a cart line that has no shop
- **THEN** the order carries the shop of the listing read at checkout
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/shop_id_test.go` `TestAnOldCartLineGetsTheShopAtCheckout`

#### Scenario: Order shop: The store keeps the shop
- **WHEN** a cart line and an order are written to a migrated database
- **THEN** they read back with the shop, and rows written without one read back empty
- **VERIFIED BY**: `contexts/ordering/order/internal/store/shop_id_pg_test.go` `TestShopIDOfCartLinesAndOrders`
