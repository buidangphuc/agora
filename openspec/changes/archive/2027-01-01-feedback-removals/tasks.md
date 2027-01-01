Last of the step. Needs all other changes of the step.

- [x] 1.1 Search `openspec/specs` for `ListOrderReturns`, `money_state`, `valued_at`, `cash_part`, `xu_part`, `voucher_part`, `auto_refund_at`, `paid_online` and `last_error_code`; compare the deltas with `main` as it is then (they fit `8a8abd10d`). Read the uses of the ambiguous names in `e2e` and `tools/seed`. Red: `older_feedback_contract_test.go` with the search and the reserved numbers (contract)
- [x] 1.2 The three proto files, `contracts/buf.yaml`; `make proto`; `buf lint`; `buf breaking`
- [x] 1.3 `order`, `edge/gateway` and `payment` without the older code
- [x] 1.4 Red then green: migration `0005_drop_sentences`, store, eraser (integration, `store/store_pg_test.go`)
- [x] 1.5 `packages/web/contract` without the older tables; `noticeText` without the stored title; tests follow
- [x] 1.6 The scenarios that change their title or test ("can_escalate", the list of returns, CPS-13) in the `FEATURES.yaml` of `order`; `FEATURES.yaml` of `contracts`, `order`, `notification`, `payment`, `gateway` and `buyer`, with `Counts-Fall:` where a count falls; the READMEs
- [x] 1.7 The plan, `run/wave-5.md`, ADR-0029
- [x] 1.8 `make check` of the four Go units, `go test ./contracts/...`, `npm run check` of `packages/web` and the four apps, `pytest --collect-only`, `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 1.9 After the deploy to `dev`: `order/{undo_feedback,cash_refund,cod_refund_claims,direct_refund,dispute_refund,goodwill_refund,return_refund_settlement,banned_seller_orders}`, `engagement/dispute_escalation`, `notification/{order_work,mark_read,alerts}`, `seller/{return_refund_ui,seller_inbox}`, `admin/{undo_work,order_team,finance_team,customer_care_team}`, `frontend/dispute_cases_ui` (e2e)
