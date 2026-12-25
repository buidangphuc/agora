## 1. Variant limits (listing, seller)

- [x] 1.1 Red tests: a variant price of one above the maximum on create, on update and on the admin path
- [x] 1.2 The variant price has the maximum of the listing price
- [x] 1.3 Tests of the variant stock limit at the maximum and one above, proven by mutation
- [x] 1.4 Red tests and limits of the listing form and `saveListingAction`

## 2. Erased account (admin)

- [x] 2.1 Red tests: the label, the missing form and the status from the gateway
- [x] 2.2 The `deleted` status in the gateway module and the page

## 3. Counts after an erasure (engagement)

- [x] 3.1 Test that both counts stay, proven by mutation

## 4. Service level (analytics)

- [x] 4.1 Red tests: a level below 0.90, and the factor over the accepted range
- [x] 4.2 Refusal before the Redis read

## 5. Verification

- [x] 5.1 README of each unit, `FEATURES.yaml` entries
- [x] 5.2 `openspec validate --strict` and `spec_sync.py --strict`
