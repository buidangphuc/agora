## 1. One lookup per batch

- [x] 1.1 Benchmark of `Write` and `WriteOrderFacts` on 0, 100,000 and 1,000,000 rows
- [x] 1.2 Red test: a batch on a table of 1,000,000 rows; tests that hold the duplicate, erasure and rollback rules
- [x] 1.3 `Write` and `WriteOrderFacts` look the batch up once and insert the new rows

## 2. Verification

- [x] 2.1 README, FEATURES.yaml entries, `openspec validate --strict`, tests of the touched packages
- [ ] 2.2 One tracking and one order scenario pass on a feature env (common e2e run)
