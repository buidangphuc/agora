Stands on `main` at `0b4efec27`. First of the step: every other change of `design.md` needs it. Three packages for three builders: section 1 first, then sections 2 and 3 side by side, which share no file. Lanes 5 and 6 start after section 1, lanes 7 and 8 after section 2, lanes 2, 3 and 4 after section 3.

## 1. Contract

- [x] 1.1 Compare every number of the design, and the blocks of the deltas, with `origin/main` and with the notes of M6 and M7; take the next free migration number
- [x] 1.2 Red: `contracts/platform/payment/v1/seller_money_contract_test.go`, `contracts/platform/notification/v1/seller_money_notice_contract_test.go`; the changed shapes in `payout_queue_contract_test.go`, whose words for `ResolvePayout` lose `PAYOUT_NOT_PENDING` and `payment:write`, `monetization_compat_test.go` (16 wallet types) and `contracts/platform/identity/v1/trust_legal_compat_test.go` (25 RPCs) (contract)
- [x] 1.3 `payment.proto`, `notification.proto` as in the design; the comment of `ResolvePayout` is written again, without `PAYOUT_NOT_PENDING`; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [x] 1.4 The check of taken codes in `money_notice_contract_test.go` becomes a list of blocks (`{1,28}`, `{100,118}`, `{150,163}`), one line for each step; `notice_code_pg_test.go` compares the number of set fields with the descriptor and sets the five new parameters
- [x] 1.5 `codesWithoutAWriter` in `contexts/messaging/notification/internal/events/audience_test.go` holds the 13 codes; a code that is written and still listed fails (red first with one code left out)
- [x] 1.6 The five RPCs in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`
- [x] 1.7 Red then green: `wallet.adjust` in `contracts/testdata/staff-permissions.json`, `staffperm/catalogue.go` and `apps/admin/src/domain/staffPermissions.ts`; `payment.wallet_adjust` in `audit-catalogue.json`, `auditx/catalogue.go`, the comment of `audit.proto`, the count in `contracts/gaps_contract_docs_test.go`, `apps/admin/src/features/admin/domain/auditCatalogue.ts`, and in `auditNamesWithoutAWriter` until `wallet-corrections` (contract, unit)
- [ ] 1.8 Check of this package: `go test ./contracts/... ./packages/go/pkg/{staffperm,auditx}/... ./edge/gateway/... ./contexts/messaging/notification/...`, `npm run check` of `apps/admin`

## 2. Words

- [ ] 2.1 Red: `views/seller-money.test.ts`, the new sets in `views/labels.test.ts`, the new codes and parameters in `views/notifications.test.ts`, the arrival words of 161 in `views/undos.test.ts` (unit, vitest)
- [ ] 2.2 The label sets, phrases and notices of the design in Vietnamese and English; `mapParams` and `valuesOf` in `views/notifications.ts`
- [ ] 2.3 Texts that must stay true in each case: `says nothing about the order after a wrong amount`, `does not say that a debt is gone after a partial write-off` (unit, vitest)
- [ ] 2.4 FAILED in `PAYOUT_STATUS_NAMES` and `PAYOUT_STATUS_COLORS` of `apps/seller`, with its case in `payment.test.ts`
- [ ] 2.5 Check of this package: `npm run check` of `packages/web` and the four apps, because a missing text stops each of them

## 3. Base of `payment`

- [x] 3.1 Red: new kinds, account and keys in `books/books_test.go`; rows that cannot be in `store/schema_pg_test.go` `TestTheTablesOfTheSellersMoneyRefuseRowsThatCannotBe`; the words of `ReconciliationRule` against `Rules` of the comparison in `reconcile/rules_contract_test.go` `TestEveryRuleOfTheContractExists`, which is red while the enum is missing (unit, integration)
- [x] 3.2 Migration `0012_seller_money` up and down; the constants and builders of `books`
- [x] 3.3 Red then green: lines and statuses in `store/ledger_lines_test.go` (`TestTheLinesAddUpToTheBalance` with every kind, `TestEveryPayoutStatusHasALineStatus`); `batch_id`, `order_id` and `batch_amount` of a line in both stores and on the wire (integration)
- [x] 3.4 Red then green: `store/seller_debt_test.go` with the table of the design for `NextDebt`, `store/seller_debt_pg_test.go` for `AfterEntries` and `OpenDebtRow` on both stores: a debt that nobody noted with a sale, a payout that comes back, a correction and a repayment; a writer that waited; the late credit as the only second teller of a release (unit, integration)
- [x] 3.5 Red then green: `events/seller_money.go` with ten golden files in `contexts/payment/payment/internal/events/testdata`, which the golden test of `notices-of-seller-money` reads (`TestTheEventsOfTheSellersMoneyMatchTheGoldenFiles`), `store/seller_money.go` and `TestAnErasedReaderGetsNoEvent` (contract, integration)
- [x] 3.6 The columns of `0012` in `PayoutRequest`, `payoutColumns` and `scanPayout`; the constructors take `*SellerMoney`; `app.go` and the test helpers follow; the in-memory stores record the events in `store/fake/seller_money.go`, whose `save` restores debts and events (`TestTheTwinForgetsAFailedRun`)
- [ ] 3.7 In one commit without another change: `ReleaseOrder` of the in-memory ledger moves to `store/fake/released_order.go`, the payout calls of `rpc/payment.go` to `rpc/payout.go`, the payout rules of `errorRules` to `rpc/payout_errors.go`, the payout errors of `payment/service.go` to `payment/payout.go`; `make check UNIT=payment` green
- [ ] 3.8 Red then green, after the move: the release of the in-memory ledger keeps seller and time in `store/fake/books.go`, and the first release wins (`TestTheTwinKeepsTheFirstRelease`); `Release` of the test helpers takes both
- [ ] 3.9 Check of this package: `make check UNIT=payment`

## 4. Proof and docs

- [ ] 4.1 One entry per scenario in `contracts/FEATURES.yaml` and the `FEATURES.yaml` of `payment`; `contracts/README.md`; the table of accounts and keys in the README of `payment`
- [ ] 4.2 With the three packages together: the checks of 1.8, 2.5 and 3.9 again
- [ ] 4.3 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

No e2e scenario: nothing that a person sees changes before the other changes. `seller-money-e2e-and-removals` has the scenarios of the step.
