## 1. Contract

- [x] 1.1 `Listing.shop_id`, `CartItem.shop_id`, `Order.shop_id`
- [ ] 1.2 `shop_id` in the search document and the search filter

## 2. listing

- [x] 2.1 Red, then code: `shop_id` in every response and every `ListingChanged`, ignored on writes
- [ ] 2.2 Red, then code: command that sends `ListingChanged` for every listing

## 3. order

- [x] 3.1 Red, then code: migration `0004_shop_id`, cart lines and orders

## 4. search and gateway

- [ ] 4.1 Red, then code: index and filter by shop

## 5. Common

- [ ] 5.1 READMEs, `FEATURES.yaml`
- [ ] 5.2 E2e: two sellers in one cart give two orders with the right shop; the search filter
- [ ] 5.3 e2e on dev, and the command in dev and staging
