## 1. Tests

- [x] 1.1 e2e step: the token of an erased seller creates no listing
- [x] 1.2 Red tests: three writes after the erasure, writes during the erasure, hash, rollback, purge, status codes, migration
- [x] 1.3 Red tests: a status event after and during the erasure

## 2. Code

- [x] 2.1 Migration `0005_erased_sellers`, mark in the erasure, look-up in the three writes
- [x] 2.2 `PERMISSION_DENIED` with a fixed text
- [x] 2.3 Purge after 14 days
- [x] 2.4 README, `FEATURES.yaml`, question DL-5 for the DPO
- [x] 2.5 A status event of a marked seller stores no user id

## 3. Common run

- [ ] 3.1 e2e: `test_seller_erasure.py`
