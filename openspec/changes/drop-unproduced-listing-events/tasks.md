## 1. Tests

- [x] 1.1 Red tests: an event of a removed type changes nothing in `search` and `engagement`; every named event type has a producer

## 2. Code

- [x] 2.1 `search`: the three handlers and `PartialUpdate` are gone
- [x] 2.2 `engagement`: the handler of `ListingStatusChanged` is gone
- [x] 2.3 Contract: the three messages are gone, with a narrow entry in `contracts/buf.yaml`
- [x] 2.4 e2e helper, READMEs, context map, `FEATURES.yaml`

## 3. Common run

- [ ] 3.1 e2e: `test_srm_stock.py`, `test_search_user_erasure.py`, `test_hybrid_retrieval.py`
