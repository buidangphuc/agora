## 1. Tests first

- [x] 1.1 e2e: a price from six listings of three sellers, and no price for a product that nobody sells
- [x] 1.2 Red unit tests for the percentiles, the limits, an outage, the adapters, the provenance and the card

## 2. Code

- [x] 2.1 `comparable_count` in `ai.proto`, stubs
- [x] 2.2 `ai`: the word search, the batch read, the comparable prices; the price table is deleted
- [x] 2.3 `apps/seller`: the card names the source or says that there is none
- [x] 2.4 README, usage docs and FEATURES.yaml

## 3. Verification

- [x] 3.1 pytest, contract tests, vitest, `tsc` and lint of the touched files
- [ ] 3.2 e2e `test_magic_listing.py` in the common run
