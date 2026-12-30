## 1. Contract

- [x] 1.1 `Listing.shop_id`, `CartItem.shop_id`, `Order.shop_id`
- [x] 1.2 `shop_id` in the search document and the search filter

## 2. listing

- [x] 2.1 Red, then code: `shop_id` in every response and every `ListingChanged`, ignored on writes
- [x] 2.2 Red, then code: command that sends `ListingChanged` for every listing

## 3. order

- [x] 3.1 Red, then code: migration `0004_shop_id`, cart lines and orders

## 4. search

- [x] 4.1 Red, then code: index and filter by shop

## 5. Common

- [x] 5.1 READMEs, `FEATURES.yaml`
- [x] 5.2 E2e: two sellers in one cart give two orders with the right shop; the search filter (run in 5.3)
- [x] 5.3 e2e on dev, and the command in dev (`staging` is off, decided by the owner on 2026-12-29)
