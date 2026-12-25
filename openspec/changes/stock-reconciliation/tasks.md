## 1. Tests first

- [x] 1.1 Red tests of the contract, `listing` and `order`

## 2. Services

- [x] 2.1 `listing`: `BatchGetReservations`
- [x] 2.2 `order`: migration `0008_reconciliation`, the two rules, wiring, `server reconcile`

## 3. Docs

- [x] 3.1 READMEs, `CONTEXT_MAP.md`, runbook, `FEATURES.yaml`

## 4. Verification

- [x] 4.1 Tests of the touched packages, `ci_local.sh specs features proto`
- [ ] 4.2 `server reconcile` lists nothing after a full e2e run on clean volumes
