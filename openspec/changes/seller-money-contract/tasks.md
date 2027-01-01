Stands on `main` at `3b676138f`. First of the step: every other change of `design.md` needs it.

## 1. Contract

- [ ] 1.1 Compare every number of the design, and the blocks of the deltas, with `origin/main` and with the notes of M6 and M7; take the next free migration number
- [ ] 1.2 Red: `contracts/platform/payment/v1/seller_money_contract_test.go`, `contracts/platform/notification/v1/seller_money_notice_contract_test.go`; the changed shapes in `payout_queue_contract_test.go`, `monetization_compat_test.go` (16 wallet types) and `contracts/platform/identity/v1/trust_legal_compat_test.go` (24 RPCs) (contract)
- [ ] 1.3 `payment.proto`, `notification.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [ ] 1.4 The check of taken codes in `money_notice_contract_test.go` becomes a list of blocks (`{1,28}`, `{100,118}`, `{150,163}`), one line for each step; `notice_code_pg_test.go` compares the number of set fields with the descriptor and sets the five new parameters
- [ ] 1.5 `codesWithoutAWriter` in `contexts/messaging/notification/internal/events/audience_test.go` holds the 13 codes; a code that is written and still listed fails (red first with one code left out)
- [ ] 1.6 The four RPCs in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`
- [ ] 1.7 Red then green: `wallet.adjust` in `contracts/testdata/staff-permissions.json`, `staffperm/catalogue.go` and `apps/admin/src/domain/staffPermissions.ts`; `payment.wallet_adjust` in `audit-catalogue.json`, `auditx/catalogue.go`, the comment of `audit.proto`, the count in `contracts/gaps_contract_docs_test.go`, `apps/admin/src/features/admin/domain/auditCatalogue.ts`, and in `auditNamesWithoutAWriter` until `wallet-corrections` (contract, unit)

## 2. Words

- [ ] 2.1 Red: `views/seller-money.test.ts`, the new sets in `views/labels.test.ts`, the new codes and parameters in `views/notifications.test.ts`, the arrival words of 161 in `views/undos.test.ts` (unit, vitest)
- [ ] 2.2 The label sets, phrases and notices of the design in Vietnamese and English; `mapParams` and `valuesOf` in `views/notifications.ts`
- [ ] 2.3 FAILED in `PAYOUT_STATUS_NAMES` and `PAYOUT_STATUS_COLORS` of `apps/seller`, with its case in `payment.test.ts`

## 3. Base of `payment`

- [ ] 3.1 Red: new kinds, account and keys in `books/books_test.go`; rows that cannot be in `store/schema_pg_test.go` `TestTheTablesOfTheSellersMoneyRefuseRowsThatCannotBe` (unit, integration)
- [ ] 3.2 Migration `0012_seller_money` up and down; the constants and builders of `books`
- [ ] 3.3 Red then green: lines and statuses in `store/ledger_lines_test.go` (`TestTheLinesAddUpToTheBalance` with every kind, `TestEveryPayoutStatusHasALineStatus`); `batch_id` and `order_id` of a line in both stores and on the wire (integration)
- [ ] 3.4 Red then green: `store/seller_debt_test.go` with the table of the design for `NextDebt`, `store/seller_debt_pg_test.go` for `AfterEntries` on both stores (unit, integration)
- [ ] 3.5 Red then green: `events/seller_money.go` with ten golden files (`TestTheEventsOfTheSellersMoneyMatchTheGoldenFiles`), `store/seller_money.go` and `TestAnErasedReaderGetsNoEvent` (contract, integration)
- [ ] 3.6 The columns of `0012` in `PayoutRequest`, `payoutColumns` and `scanPayout`; the constructors take `*SellerMoney`; `app.go` and the test helpers follow; the in-memory stores record the events
- [ ] 3.7 In one commit without another change: `ReleaseOrder` of the in-memory ledger moves to `store/fake/released_order.go`, the payout calls of `rpc/payment.go` to `rpc/payout.go`, the payout rules of `errorRules` to `rpc/payout_errors.go`, the payout errors of `payment/service.go` to `payment/payout.go`; `make check UNIT=payment` green

## 4. Proof and docs

- [ ] 4.1 One entry per scenario in `contracts/FEATURES.yaml` and the `FEATURES.yaml` of `payment`; `contracts/README.md`; the table of accounts and keys in the README of `payment`
- [ ] 4.2 `go test ./contracts/... ./packages/go/pkg/{staffperm,auditx}/... ./edge/gateway/... ./contexts/messaging/notification/...`; `npm run check` of `packages/web` and the four apps, because a missing text stops each of them
- [ ] 4.3 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

No e2e scenario: nothing that a person sees changes before the other changes. `seller-money-e2e-and-removals` has the scenarios of the step.
