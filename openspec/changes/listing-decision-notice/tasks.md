## 1. E2E track

- [x] 1.1 Scenario `Moderation: A banned listing sends its seller one notice` in `seller/listing_moderation.feature`

## 2. Code track (notification)

- [x] 2.1 Red tests: each decision, replay, price edit, newer decisions, hold, delete, a failed insert, the shared listing events
- [x] 2.2 Table `listing_decision_seen` and the notice in the listing consumer

## 3. Specs and docs

- [x] 3.1 `FEATURES.yaml` and README of notification
- [x] 3.2 `openspec validate --strict` and `spec_sync.py --strict`

## 4. Verification

- [x] 4.1 Suites of the unit and the local gate
- [ ] 4.2 The e2e scenario on the integrated stack
