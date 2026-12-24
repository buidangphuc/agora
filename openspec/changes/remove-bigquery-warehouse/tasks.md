## 1. Code track (analytics, gitops)

- [ ] 1.1 Red tests: the removed settings are ignored and undeclared, the query service is always served, no manifest names them
- [ ] 1.2 Delete the BigQuery writer, the driver setting, the type checks in the consumer and the second column type
- [ ] 1.3 The two cluster manifests and the e2e job runner

## 2. Specs and docs

- [ ] 2.1 FEATURES.yaml of `analytics`; README, `analytics.proto` comments, ADR-0013 and the data architecture page
- [ ] 2.2 `openspec validate --strict` and `spec_sync.py --strict`

## 3. Verification

- [ ] 3.1 Suites of the touched units and the local gate
