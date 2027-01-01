Needs `seller-money-contract`. Runs beside the other lanes. Merges after `seller-money-in-admin-app`, whose texts the new refusal rows need. 1 first, then 2 and 3 one after another; 4 can run beside 3.

## 1. Red first

- [ ] 1.1 `store/payout_states_pg_test.go` `TestAPayoutThatComesBackGivesTheMoneyBackOnce`: completed, then FAILED twice, then eight times at once on a second payout. Red because nothing leaves COMPLETED (integration)
- [ ] 1.2 `store/payout_states_test.go` `TestTheTableOfAPayout`: 5 states by 5 calls of the design, every cell, on `NextPayout` and on both stores (unit, integration)

## 2. Migration and store

- [ ] 2.1 Red: `store/schema_pg_test.go` `TestThePayoutsOfBeforeKeepTheirFacts` and `TestAPayoutRowHoldsItsFacts` (integration)
- [ ] 2.2 `0013_payout_states` up and down. The helpers of the tests that insert or update a payout row directly give the facts that the CHECKs want: `events/user_erasure_test.go`, `app/erasure_test.go`, `rpc/payout_obligations_test.go`, `store/{payout_obligations,payout_queue}_test.go`, `reconcile/money_test.go` (only its function `payout`)
- [ ] 2.3 `PayoutDecision`, `NextPayout`, `ResolvePayoutTx`, `returnPayout` in `store/payout_tx.go`, the twin in `store/fake`; 1.1 and 1.2 green
- [ ] 2.4 Red then green: way back of an erased owner, debt closed by a way back, event in the transaction, failed outbox write (`store/payout_states_pg_test.go`, integration)
- [ ] 2.5 Red then green: `EraseAccount` under the seller lock with the race against a payout that comes back (`store/payout_erasure_test.go`, integration); `events/user_erasure.go`; no `MaskedText` left
- [ ] 2.6 Red then green: `ListPayouts` by status, reference and unclaimed, and the plans of the four reads (`store/payout_queue_test.go`, integration)
- [ ] 2.7 Red then green: `reconcile/payout_test.go`; `PayoutErrors` by `updated_at` with the way back that `unclaimed` says (integration)

## 3. Service and RPC

- [ ] 3.1 Red: `rpc/payout_resolve_test.go` (facts of each outcome, refusals, audit metadata, no service), `rpc/banned_seller_test.go`, `rpc/finance_rights_test.go` with `TestNoServiceResolvesAPayout` in place of `TestTheServiceStillResolvesAPayout` (unit)
- [ ] 3.2 `payment.CheckPayoutDecision`, `rpc/payout_resolve.go`, `rpc/payout_errors.go`, the constants of `rpcerr`, the rows `PAYOUT_*` of `refusal-reasons.json`; `go test ./contracts/...`
- [ ] 3.3 Red then green: `rpc/payout_queue_test.go`: number in full in two states, masked in three; exactly one filter; `can_approve`; `rpc/payout.go`: the history with references, codes and times
- [ ] 3.4 The other tests that complete a payout in one step take two: `payment/{payout,payout_balance,payout_resolve_hold,xu_review}_test.go`, `store/{payout_tx,payout_cover,payout_obligations,account_status_pg,wallet_property,ledger_lines}_test.go`, `rpc/{error_table,refusal_reasons,payout_kyc_gate}_test.go`. Names that other main specs cite stay

## 4. Docs and proof

- [ ] 4.1 README of `payment`: the rows of `ResolvePayout`, `ListPayouts`, `ListPayoutHistory`, the event table, refusals, `payout_requests`, `erased_accounts`; `readme_test.go` asks for `erased_accounts` instead of "Đã xóa"
- [ ] 4.2 One entry per scenario in `FEATURES.yaml` of `payment`, in an own block; the entries of the scenarios that go are removed
- [ ] 4.3 `make check UNIT=payment` green with no skipped test; the contract test of refusals in `apps/admin` green after `seller-money-in-admin-app` is in
- [ ] 4.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 5. e2e, written by `seller-money-e2e-and-removals`

Listed here so that nothing is lost; no file of `e2e` is changed in this lane.

- [ ] 5.1 `admin/payout_queue.feature`: approve, pay with a reference, the bank returns it, the money is back once; a banned seller is released at the approval
- [ ] 5.2 `admin/finance_team.feature`, `admin/staff_groups.feature`: a rejection by code, the outcomes of the contract
