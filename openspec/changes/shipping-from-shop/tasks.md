## 1. Contract and data

- [ ] 1.1 Red, then data: `region` of each province in `units.json`, written by `tools/admin_units/build.py`; `RegionOf` in the Go package, `region` in the TypeScript one
- [ ] 1.2 Red, then fields: `Listing.ship_from_province`, `Order.ship_from_province`, `Order.ship_from_name`, `Order.estimated_delivery_at`, `CalculateShippingFeeRequest.ship_from_province`

## 2. listing

- [ ] 2.1 Red, then code: the sending province in every response, not in events, ignored on writes

## 3. order

- [ ] 3.1 Red, then code: fee and days from both provinces, over 34 x 34 provinces
- [ ] 3.2 Red, then code: preview and order take the province of each shop from its listings
- [ ] 3.3 Red, then code: migration `0005_ship_from`, stored and returned with the order

## 4. Apps

- [ ] 4.1 Red, then code: the product page asks with the sending province and names it
- [ ] 4.2 Red, then code: sending province and promised day on the order pages of buyer, seller and admin

## 5. Common

- [ ] 5.1 READMEs, `FEATURES.yaml`
- [ ] 5.2 E2e: a cart of two shops in two provinces, the order pages, the present fee steps (run in 5.3)
- [ ] 5.3 e2e on dev
