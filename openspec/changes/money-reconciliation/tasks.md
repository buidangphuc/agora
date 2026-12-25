## 1. Tests first

- [ ] 1.1 Red tests of the contract, `order`, `payment`, `packages/go/pkg/reconcile` and the alert rules
- [ ] 1.2 e2e scenario "A payment whose order stayed behind is listed until the order follows"

## 2. Contract and order

- [ ] 2.1 `ListOrderMoney`, its scope, paging and index

## 3. Payment

- [ ] 3.1 `packages/go/pkg/reconcile`: items, two-run rule, lock, schedule, gauges, command
- [ ] 3.2 Migration `0007_reconciliation`, the six rules, wiring, `server reconcile`

## 4. Operations

- [ ] 4.1 Alert rules in both files, runbook page

## 5. Docs

- [ ] 5.1 READMEs, `CONTEXT_MAP.md`, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 Tests of the touched packages, `ci_local.sh specs features proto`
- [ ] 6.2 e2e `test_reconciliation.py` on a feature env
- [ ] 6.3 `server reconcile` lists nothing after a full e2e run on clean volumes
