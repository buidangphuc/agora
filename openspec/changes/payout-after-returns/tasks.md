## 1. Contract

- [x] 1.1 `OrderReturnsClosed`; `withdrawable` and `held` in `GetWalletBalanceResponse`

## 2. E2e first

- [x] 2.1 The payout helper ships and completes the order and waits for the release; scenarios of `payout_queue.feature` and the plan helpers follow
- [x] 2.2 `seller/payout_hold.feature`

## 3. order

- [x] 3.1 Red, then code: migration 0002, the sweep, the event
- [x] 3.2 Red, then code: the return request checks window and mark under the lock

## 4. payment

- [x] 4.1 Red, then code: migration 0002, consumer, held amount by order
- [x] 4.2 Red, then code: fee from the whole balance, coverage of a payout after a fee
- [x] 4.3 `GetWalletBalance`, obligations; both settings removed everywhere

## 5. Seller app

- [x] 5.1 Wallet page, payout button, texts of the fee

## 6. Common

- [x] 6.1 READMEs, ADR-0009, `FEATURES.yaml`, `DATA_ARCHITECTURE.md`
- [x] 6.2 e2e on a feature env or on staging
