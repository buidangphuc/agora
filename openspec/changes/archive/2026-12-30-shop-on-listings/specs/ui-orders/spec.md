## MODIFIED Requirements

### Requirement: Order screens show only real data

Order rows SHALL show the name of the shop of the order's seller (read from `shop` with `BatchGetShops`), falling back to "Shop #" followed by the first 6 characters of the seller id only when the name is
empty. Order screens SHALL NOT render invented values (delivery estimates, carrier names, shop stats, ratings
or badges not present in the order, shipment or saga responses); a block with no data SHALL be hidden or show
`Empty`.

#### Scenario: Order row shows the real shop name

- **WHEN** the shop of an order's seller is named "Cửa hàng Hoa Mai"
- **THEN** the order row shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `shows the real shop display name`, `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `looks up shop names only for the visible orders`, `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`, `apps/buyer/src/lib/gateway/shops.contract.test.ts` `shop names read a generated BatchGetShopsResponse`

#### Scenario: Empty shop name falls back

- **WHEN** the seller has no shop or its name is empty
- **THEN** the order row shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `falls back to Shop #<6 chars> for an empty name`
