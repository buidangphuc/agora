1, 2 and 3 have no common file and can run side by side.

## 1. analytics

- [x] 1.1 Red: `internal/events/undo_facts_test.go` with the worked numbers, the order whose vouchers paid all goods with a goodwill refund of its whole shipping, the cash undo, and the older events that give no row; the generator of `TestAnySplitOfRefundsSumsToTheLineValue` builds `UndoDecided` (unit)
- [x] 1.2 `undoFacts`; the three old handlers with `direct_refund_test.go` go; `order_contract_test.go` reads `undo_decided_cancel_provider.golden.json`, which `one-decider-contract` added, in the place of `order_cancelled_paid` (contract)
- [x] 1.3 `order_facts_net_test.go` with redelivery and an erased buyer (integration)

## 2. notification

- [x] 2.1 Red: a table test of the table in the design in `internal/events/order_build_test.go`, and the consumer tests of the `VERIFIED BY` lines in `internal/events/order_test.go` (unit, integration)
- [x] 2.2 The handler, several notices per event, the texts

## 3. referral

- [x] 3.1 Red: `internal/consumer/returns_closed_test.go`, `internal/store/held_rewards_test.go`, `internal/store/attribution_pg_test.go`, `internal/referral/sweeper_test.go`, `internal/store/index_plan_pg_test.go` (unit, integration)
- [x] 3.2 Migration `0002_returns_closed` up and down; `ApplyReturnsClosed`, `ApplyOrderCompleted`, `ReleaseDue`, the purge, the in-memory store. `TestNoSQLOfTheServiceTypesACodeValue` stays green
- [x] 3.3 `e2e/tests/e2e/features/referral/referral_reward.feature` and its steps; `pytest --collect-only`

## 4. Together

- [x] 4.1 The blocks of the three units in `contracts/event_types_contract_test.go` (contract). Green with `goodwill-refund` merged
- [x] 4.2 `FEATURES.yaml` of the three units: new entries, changed text and tests of `order-facts`, `notification-order-work` and `referral-service`; entries that go with the commit trailer `Counts-Fall`
- [x] 4.3 README of `analytics` (lines 43-46, 229), `notification` (66-68), `referral` (74, 79, 154)
- [ ] 4.4 `make check UNIT=analytics`, `UNIT=notification`, `UNIT=referral` with no skipped test; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
