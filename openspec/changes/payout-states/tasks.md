Needs `seller-money-contract`. Runs beside the other lanes. Merges after `seller-money-in-admin-app`, whose texts the new refusal rows need, and before `wallet-corrections`, whose source test wants the call of `AfterEntries` from 2.3. Shared files: only the blocks that the proposal names. 1 first, then 2 and 3 one after another; 4 can run beside 3.

## 1. Red first

- [x] 1.1 `store/payout_states_pg_test.go` `TestAPayoutThatComesBackGivesTheMoneyBackOnce`: completed, then FAILED twice, then eight times at once on a second payout. Red because nothing leaves COMPLETED (integration)
- [x] 1.2 `store/payout_states_test.go` `TestTheTableOfAPayout`: PENDING, PROCESSING, COMPLETED, REJECTED, FAILED with NOT_SENT and FAILED with RETURNED_BY_BANK, each by 5 calls, on `NextPayout` and on both stores (unit, integration)

## 2. Migration and store

- [x] 2.1 Red, at the end of `store/schema_pg_test.go`: `TestThePayoutsOfBeforeKeepTheirFacts` and `TestAPayoutRowHoldsItsFacts` (integration)
- [x] 2.2 `0013_payout_states` up and down. The helpers of the tests that insert or update a payout row directly give the facts that the CHECKs want: `events/user_erasure_test.go`, `app/erasure_test.go`, `rpc/payout_obligations_test.go`, `store/{payout_obligations,payout_queue}_test.go`, `reconcile/money_test.go` (only its function `payout`)
- [x] 2.3 `PayoutDecision`, `NextPayout`, `ResolvePayoutTx`, `returnPayout` in `store/payout_tx.go`, the twin in `store/fake`; 1.1 and 1.2 green
- [x] 2.4 Red then green: `TestThePayoutOfAnErasedOwnerIsUnclaimed`, `TestAWayBackClosesTheDebt`, `TestAWayBackOpensADebtThatNobodyNoted`, `TestEachStepOfAPayoutIsToldOnce`, `TestAPayoutDoesNotMoveWithoutItsEvent` in `store/payout_states_pg_test.go` (integration). In this branch a refund opens no debt yet: `inUndoTx` gets its call of `AfterEntries` in `wallet-corrections`. So the first debt test writes the undo batch and calls `AfterEntries` itself in one transaction, and the second writes the batch without the call. The way through a real refund is `TestARefundAfterThePayoutOpensADebt` of `wallet-corrections`. `store/undo.go` is not touched
- [x] 2.5 Red then green: `EraseAccount` under the seller lock with `TestAnErasureAndAPayoutThatComesBackDoNotOverlap`, `TestATypedTextDoesNotEraseAnAccount` and `TestARequestAndAnErasureLeaveNoBankDetails` (`store/payout_erasure_test.go`, integration); `RequestPayoutTx` asks `AccountErased` after the stored key and before the ban, in both stores; `events/user_erasure.go`; no `MaskedText` left
- [x] 2.6 Red then green: `ListPayouts` by status, code and unclaimed (`TestPayoutsAreFoundByCodeAndAsUnclaimed`), and the plans of the four reads with 100000 rows (`TestThePayoutReadsUseTheirIndexes`) in `store/payout_queue_test.go` (integration)
- [x] 2.7 Red then green: `reconcile/payout_test.go` with `TestAWrongWayBackIsFound` (it drops `payout_requests_code_check` as the owner for the case without a code), `TestAPayoutThatComesBackLaterIsComparedAgain` and `TestTheTextOfAWrongPayoutStaysWhileItMoves`; `PayoutErrors` by `updated_at` with the way back that `unclaimed` says and the texts of the design (integration)

## 3. Service and RPC

- [x] 3.1 Red: `rpc/payout_resolve_test.go` with `TestEachOutcomeNeedsItsFacts`, `TestTheApprovalMakesTheTransferCode` and the audit metadata, `rpc/banned_seller_test.go` with `TestABanAfterTheApprovalStopsNothing`, `TestATransferForAFailedPayoutSaysThatTheMoneyIsBack` and `TestAnErasedSellerCannotAskForAPayout` beside them (unit)
- [x] 3.2 Red: `rpc/finance_rights_test.go` (unit)
  - `TestNoServiceResolvesAPayout` in place of `TestTheServiceStillResolvesAPayout`: a service with `payment:write`, one with the name `payout.decide` and one with both, each of the four outcomes, with and without `release_banned`; nothing is audited
  - `TestNobodyDecidesTheOwnPayout`: a seller with `payout.decide`, each of the four outcomes on a payout in the status that allows it; nothing is audited and nothing moves; another member can
  - `TestThePayoutHistoryIsMaskedForStaff` with a payout in each of the five states
  - these stay with their names: `TestEachFinancePermissionOpensItsOwnCalls`, `TestAViewPermissionDecidesNothing`, `TestEveryFinanceDecisionIsAuditedFirst`, `TestThePayoutHistoryIsMaskedForStaff`. Their decision becomes APPROVED, and the completed payout of `newFinanceWorld` is approved and completed by a member
- [x] 3.3 `payment.CheckPayoutDecision`, `rpc/payout_resolve.go`, `rpc/payout_errors.go`, the constants of `rpcerr`, the rows `PAYOUT_*` of `refusal-reasons.json` (three new ones, `PAYOUT_NOT_PENDING` goes); `go test ./contracts/...`. Then `grep -rnE 'PAYOUT_NOT_PENDING|ReasonPayoutNotPending|ErrPayoutNotResolvable' contexts/payment contracts` finds nothing: the Go tests that name them today are `rpc/payout_queue_test.go`, `store/{payout_tx,wallet_property}_test.go` and `readme_test.go`
- [x] 3.4 Red then green: `rpc/payout_queue_test.go`: number in full in two states, masked in three; exactly one filter; balance and ban in a row of each state and in the search by code; `TestAnApprovedPayoutThatIsNoLongerCoveredIsMarked`; `TestListPayoutsReturnsBalanceAndCanApprove` in place of `…CanComplete`; `rpc/payout.go`: the history with transfer codes, reasons and times
- [x] 3.5 The other tests that complete a payout in one step take two: `payment/{payout,payout_balance,payout_resolve_hold,xu_review}_test.go`, `store/{payout_tx,payout_cover,payout_obligations,account_status_pg,wallet_property,ledger_lines}_test.go`, `rpc/{error_table,refusal_reasons,payout_kyc_gate}_test.go`. `TestResolvePayoutProcessingIsRefused` goes: `TestTheTableOfAPayout` covers it. `TestResolvePayoutAdminAndPaymentWriteServiceAreAllowed` becomes `TestAMemberWithPayoutDecideTakesAPayoutThroughItsStates`, without the service. The other names that the specs cite stay
- [x] 3.6 Merge with M6 and M7: take `main` in, then the list of the design, "Merge with M6 and M7": `TestAPendingPayoutMustCoverTheCashDebt` at APPROVED with `can_approve`, `money` in the constructors of their new tests, `money_short` after a ruling; `make check UNIT=payment`. Not needed while neither is on `main`; then the second to merge does it (integration) Neither was on `main` at the archive; `plans/money-flows/run/wave-8.md` lists this work for the second to merge.

## 4. Docs and proof

- [x] 4.1 README of `payment`: the rows of `ResolvePayout`, `ListPayouts`, `ListPayoutHistory`, the event table, refusals, `payout_requests`, `erased_accounts`; `readme_test.go` asks for `erased_accounts` instead of "Đã xóa"
- [x] 4.2 One entry per scenario in `FEATURES.yaml` of `payment`, in an own block; the entries of the scenarios that go are removed. The present entries "Finance rights: …" get the texts of the delta of `finance-staff-access` in `seller-money-access` (nine permissions, the service path with `TestNoServiceResolvesAPayout`, five states, the texts of view and audit), and "Finance rights: Nobody decides about the own payout" is new
- [x] 4.3 `make check UNIT=payment` green with no skipped test; the contract test of refusals in `apps/admin` green after `seller-money-in-admin-app` is in
- [x] 4.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 5. e2e, written by `seller-money-e2e-and-removals`

Listed here so that nothing is lost; no file of `e2e` is changed in this lane.

- [x] 5.1 `admin/payout_queue.feature`: approve, pay with the code of the system, the bank returns it, the money is back once; a banned seller is released at the approval; a transfer for a payout that was recorded as not sent keeps the dialog open Written in `seller-money-e2e-and-removals`; runs on `dev` after the merge.
- [x] 5.2 `admin/finance_team.feature`, `admin/staff_groups.feature`: a rejection by code, the outcomes of the contract Written in `seller-money-e2e-and-removals`; runs on `dev` after the merge.
