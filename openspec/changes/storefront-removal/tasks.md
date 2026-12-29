## 1. Contract

- [ ] 1.1 RPCs and messages out of `listing.proto` and `shop.proto`, `buf breaking` opened for the two files, compatibility tests changed on purpose

## 2. Services and gateway

- [ ] 2.1 Red, then code: migration `0003`, `shop_id NOT NULL`, its refusal on a row without a shop
- [ ] 2.2 `listing`: storefront code, `open-shops`, the filling of empty `shop_id` and the erasure of `storefronts` go
- [ ] 2.3 `shop` and `identity`: `ImportShop` and `shop.import` go
- [ ] 2.4 `gateway`: the three forwarders go

## 3. Common

- [ ] 3.1 Present requirements, `FEATURES.yaml`, READMEs, docs
- [ ] 3.2 A test that no code outside the migrations names the table `storefronts`
- [ ] 3.3 e2e on dev
