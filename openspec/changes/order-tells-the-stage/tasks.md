Needs `undo-feedback-contract` and logistics step L3 in `main`. Runs beside `notices-of-money`, `payment-plain-answers` and the app lanes of `feedback-in-apps`.

Tasks 1 and 2 are part A and are merged into the branch of the step on their own, with `make check` of `order` and `payment` green; tasks 3 to 5 are part B.

## 1. The stage

- [ ] 1.1 Copy the present text of the block that the design lists from `main` into the delta of `undo-record`; take the next free migration number
- [ ] 1.2 Red: `store/stage_test.go` with the whole table and the deadlines (unit)
- [ ] 1.3 Migration up and down (integration, `store/migration_test.go`); the new fields of `Undo` in `undoColumns`; `store/stage.go`

## 2. Telling a change

- [ ] 2.1 Red: `store/stage_change_pg_test.go` (with an erased buyer and an erased seller), `store/stage_pg_test.go`, `events/undo_money_test.go`, `rpc/undo_actor_test.go` (integration)
- [ ] 2.2 `By` through handlers, service and stores; `writeStageChange`; `moveCash`, `ApplyUndoAnswer`, `RetryUndo` with it; the builders of the three events; `EraseUser` marks the orders
- [ ] 2.3 The golden files of `UndoDecided` and `contracts/testdata/undo-series.json` with the new fields; the test of `payment` that reads them; `contracts/event_types_contract_test.go`
- [ ] 2.4 Red then green: the expected parts in the event of an approval (`store/return_changed_test.go`)
- [ ] 2.5 Red then green: the reason of a rejection (`rpc/decide_return_test.go`), stored, sent, audited

## 3. One input, one quote

- [ ] 3.1 Red: `store/undo_quote_property_test.go`, `rpc/undo_quote_test.go` with the attack probes (property, integration)
- [ ] 3.2 `store/undo_input.go`; `decideUndo`, `CreateReturnCapped`, `RefundGoodwill`, `RuleReturn` on it; `reservedAmounts` goes; every existing property test stays green unchanged
- [ ] 3.3 `QuoteUndo`

## 4. Lists

- [ ] 4.1 Red: `rpc/undo_list_test.go`, `rpc/undo_actions_pg_test.go`, `store/undo_input_pg_test.go` (integration)
- [ ] 4.2 `store/undo_actions.go` with the rules moved to where the writes read them; `ListOrderUndos`
- [ ] 4.3 Red: `store/undo_work_pg_test.go` with the plans, `rpc/undo_work_pg_test.go`, `rpc/undo_work_test.go` (integration)
- [ ] 4.4 `ListUndoWork`; the limits as constants in `undo_metrics.go`, the gauge on `booking_state_at`; `StaffReturnRow.undo`

## 5. Gateway, docs, proof

- [ ] 5.1 Red: `order_undo_test.go`, `write_once_test.go`, `rpc_classification_test.go`; then the forwarders (contract)
- [ ] 5.2 README of `order` (RPCs, tables, events, event ids) and of the gateway; `docs/runbooks/{alerts,reconciliation}.md`; `docs/architecture/DATA_ARCHITECTURE.md`; a line in ADR-0029 with the stages as built
- [ ] 5.3 One entry per scenario in the `FEATURES.yaml` of `order` and `gateway`
- [ ] 5.4 `make check` of `order`, `payment` and `gateway`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
