## 1. Contract

- [x] 1.1 Take `origin/main` into the branch and compare every number of the design with it and with the branches of logistics
- [x] 1.2 Red: `contracts/platform/payment/v1/undo_money_contract_test.go`, `contracts/platform/order/v1/undo_answer_contract_test.go`, additions to `undo_contract_test.go` and the descriptor tests that list the fields of `OrderMoney`, `GetUserObligationsResponse`, `ProviderRefund` and `WalletTransactionType` (contract)
- [x] 1.3 `payment.proto`, `order.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [x] 1.4 `RetryUndoBooking` in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`; `go test ./contracts/... ./edge/gateway/...` green

## 2. Calculation

- [x] 2.1 Red: `goods_voucher` in `contracts/testdata/undo-vectors.json` and the property `TestGoodsAndTheirVoucherAddUpToTheGoodsSold` (unit, property)
- [x] 2.2 `Parts.GoodsVoucher`; `Undo.VoucherGoods` in `order`, the field in `events/undo.go`, the six golden files (contract)

## 3. Books of `payment`

- [x] 3.1 Red: `books/books_test.go` with the worked numbers, `books/books_property_test.go` with random orders whose undos are booked in any order, `books/write_pg_test.go` with the trigger, the conflict and the keys (unit, property, integration)
- [x] 3.2 Migration `0007_books` up and down (integration, `store/schema_pg_test.go`)
- [x] 3.3 Package `books`; the source test `store/ledger_writers_test.go`
- [x] 3.4 The moves of the design in one commit without another change; `make check UNIT=payment` green

- [x] 3.5 Red then green: `store/fake/books.go` with `TestTheBooksInMemoryFollowTheRulesOfTheStore` (integration)

## 4. What the lanes share

- [x] 4.1 Red then green: `P/events/undo_money.go` with its four golden files (`TestTheAnswersMatchTheGoldenFiles`) (contract)
- [x] 4.2 Red then green: `O/events/undo_series_test.go` and `contracts/testdata/undo-series.json` (`TestTheSeriesAreWhatOrderDecides`, `TestASeriesThatOrderDidNotDecideIsRefused`) (contract, property)

## 5. Web contract

- [x] 5.1 Red then green: `ledger-labels`, `CashState` in `orders.test.ts` (unit, vitest)

## 6. Proof and docs

- [x] 6.1 Entries in `contracts/FEATURES.yaml` and in the `FEATURES.yaml` of `payment` and `order`, one per scenario; `contracts/README.md`
- [x] 6.2 `make check` of `payment` and `order`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
