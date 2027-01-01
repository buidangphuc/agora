## Why

The SQL of `order` still holds statuses, methods, reasons and states typed as numbers and words, and the guard that the other services run was never run over it, nor over `audit`, `shop` and `notification`. The guard also did not read a typed value compared with a parameter (`$2 = 3`). `subscription_plans.features` has no reader left.

## What Changes

- No SQL text of `order` holds a typed code value. A value is a query parameter, or the text is built from the constant where a partial index, an `ON CONFLICT ... WHERE` or a statement that compares the new status with several states needs the literal. Behaviour does not change.
- `sqlguard` also finds a typed value compared with a parameter, and runs over `order`, `audit`, `shop` and `notification`.
- Migration `0005_drop_plan_features` of `promotion` drops `subscription_plans.features`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `typed-app-values`: the SQL of a service types no code value.
- `promotion-plan-billing`: the plan catalogue stores no sentence.

## Impact

`packages/go/pkg/sqlguard`, the store of `contexts/ordering/order`, guard tests of `audit`, `shop` and `notification`, one migration of `promotion`. No contract, event or API change.

## Non-goals

- Status values that are parameters today although a partial index exists.
- The library SQL of `packages/go/pkg/outbox` and `testkit`.

## Non-functional requirements

- The sweeps keep their partial indexes: `EXPLAIN (GENERIC_PLAN)` tests name the index.
- A rollback of `promotion` by one version works: that version does not select `features`.

## Data classification

internal: codes only. No personal data is added or moved.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Order state | Tampering: a changed number of an enum leaves a typed SQL value behind and a wrong order moves | The values come from the constants, and the guard fails on a typed one |
| Sweeps | Denial of service: a literal turned into a parameter loses the partial index and a sweep scans the table | Plan tests fail when the index is not used |

## Rollout and rollback

The migration runs before the new `promotion`. The down step adds the column again with an empty default.
