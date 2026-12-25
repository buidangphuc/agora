## 1. Tests first

- [ ] 1.1 e2e: a guest's click is free, a buyer's first click costs one bid, the second is free
- [ ] 1.2 Red tests: store, purge, gRPC, seller table

## 2. Implementation

- [ ] 2.1 Contract: `AdCampaign.unbilled_clicks`
- [ ] 2.2 `promotion`: migration `0006`, `RecordClick`, purge, README
- [ ] 2.3 Seller app: two columns

## 3. Verification

- [ ] 3.1 Go tests of `promotion`, Vitest of the table and the mapper, `tsc` and lint
- [ ] 3.2 e2e: `buyer_sponsored_slots.feature`
