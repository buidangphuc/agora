## 1. E2E track (e2e)

- [x] 1.1 The export helper of the eval steps writes the file name and the columns of the real export

## 2. Code track (eval, analytics)

- [x] 2.1 The contract fixture, written by the export of `analytics`, and its test there; the erasure of a card click
- [x] 2.2 Red tests in `eval`: the pull on the fixture, cards outside an answer, an export without clicks, one file only
- [x] 2.3 The reader of `eval`; `units.yaml` selects `eval` when the fixture changes; the compose mount

## 3. Code track (buyer)

- [x] 3.1 Red tests: one `select_item` per click, no answer id without one, no free text on the wire
- [x] 3.2 The event in `AssistantChat`

## 4. Specs and docs

- [x] 4.1 Deltas, FEATURES.yaml of `buyer`, `eval` and `analytics`, the READMEs of `eval` and `analytics`
- [x] 4.2 `openspec validate --strict` and `spec_sync.py --strict`

## 5. Verification

- [x] 5.1 Go suites of the changed packages with real stores, the check of the buyer app and the local gate
- [ ] 5.2 On a feature env: `eval/consent_sweep.feature` and the eval erasure scenario, which use the changed export helper
