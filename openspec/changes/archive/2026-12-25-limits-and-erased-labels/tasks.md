## 1. Variant limits (listing, seller)

- [x] 1.1 Red tests: a variant price of one above the maximum on create, on update and on the admin path
- [x] 1.2 The variant price has the maximum of the listing price
- [x] 1.3 Tests of the variant stock limit at the maximum and one above, proven by mutation
- [x] 1.4 Red tests and limits of the listing form and `saveListingAction`, for the listing and its variants
- [x] 1.5 Red tests: reserved units that no longer fit, on release, after commit and on the sweep, and a restock during a reserve
- [x] 1.6 A stock change counts the units that are not released

## 2. Erased account (admin)

- [x] 2.1 Red tests: the label, the missing form and the status from the gateway
- [x] 2.2 The `deleted` status in the gateway module and the page
- [x] 2.3 Red tests, reason and message for an account erased after the page was loaded

## 3. Counts after an erasure (engagement)

- [x] 3.1 Test that both counts stay, proven by mutation

## 4. Service level (analytics)

- [x] 4.1 Red tests: a level below 0.90, and the factor over the accepted range
- [x] 4.2 Refusal before the Redis read

## 5. Verification

- [x] 5.1 README of each unit, `FEATURES.yaml` entries
- [x] 5.2 `openspec validate --strict` and `spec_sync.py --strict`
