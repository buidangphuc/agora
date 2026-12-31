Needs `transfer-answers` and `order-reads-answers`, merged. One after another.

## 1. Join

- [ ] 1.1 Merge the two lanes. `make check` of `payment` and `order` green with no skipped test before anything is removed
- [ ] 1.2 The seam once more on the merged code: `UPDATE_GOLDEN` changes neither `undo-series.json` nor a golden file

## 2. Search

- [ ] 2.1 Red: `contracts/platform/order/v1/old_books_contract_test.go`: the removed names are gone and their numbers reserved, `cod_share` has its sale fields (contract)
- [ ] 2.2 Search the names of the tables, the column, `RefundedReturn`, `ValuedReturn`, `LEGACY` and `WalletTransaction` in `apps`, `edge`, `contexts`, `packages`, `e2e`, `infra`, `tools`: list the hits in the report

## 3. Removal

- [ ] 3.1 Migration `0009_old_books` up and down (integration, `store/schema_pg_test.go`); `LedgerEntryID` leaves the Go types
- [ ] 3.2 `order`: `store/order_money.go`, `rpc/order_money.go` without the two lists
- [ ] 3.3 The contract as in the design; `make proto`; `buf breaking`; the descriptor tests that pin removed names; the apps without LEGACY
- [ ] 3.4 `e2e`: no step reads or writes a removed table; `pytest --collect-only`

## 4. Docs and manifests

- [ ] 4.1 The docs of the design
- [ ] 4.2 `FEATURES.yaml` of `payment`, `order` and `contracts`: about 40 entries of `payment` name an old table; entries of tests that go with the commit trailer `Counts-Fall`

## 5. Proof

- [ ] 5.1 `make check` of `payment`, `order`, `gateway`, `identity` and `referral` with no skipped test; `go test ./contracts/... ./packages/go/...`; `npm run check` in the apps
- [ ] 5.2 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 5.3 A review of the merged branch by lens, with a second reader who tries to refute each finding (lesson of wave 2)
- [ ] 5.4 After the merge, on `dev`, with the data of `order` and `payment` reset: `payment/{undo_answers,plp_settlement_credit,plp_refund_deduction,psc_commission,cumulative_refunds,provider_refund,cod_platform_share,xu_refunds,xu_settlement,admin_refund_audit}`, `order/{goodwill_refund,direct_refund,cash_refund,cod_refund_claims,return_refund_settlement,dispute_refund,banned_seller_orders}`, `seller/{payout_hold,return_refund_ui,seller_plans}`, `admin/{payout_queue,finance_team}`, `referral/referral_reward`, `frontend/account_privacy_ui`
