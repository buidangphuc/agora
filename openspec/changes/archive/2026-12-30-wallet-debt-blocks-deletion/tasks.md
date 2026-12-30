## 1. Tests

- [x] 1.1 `Wallet debt blocks deletion` is proven by the tests of `identity` and `payment`; no e2e scenario

## 2. Backend

- [x] 2.1 Contract `debt_balance` and the reason `WALLET_DEBT`
- [x] 2.2 payment: debt from the ledger sum
- [x] 2.3 identity: blocker for the request and the erasure sweeper

## 3. Buyer app

- [x] 3.1 Text for `WALLET_DEBT` on the privacy page

## 4. Verification

- [x] 4.1 `openspec validate wallet-debt-blocks-deletion --strict` and `spec_sync.py wallet-debt-blocks-deletion --strict`
- [x] 4.2 `TestRequestAccountDeletionWalletDebtBlocks` of `identity` green
