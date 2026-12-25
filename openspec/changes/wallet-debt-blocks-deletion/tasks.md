## 1. E2E track (e2e)

- [ ] 1.1 [e2e] capability: identity-account-deletion scenario: `Wallet debt blocks deletion`

## 2. Backend

- [x] 2.1 Contract `debt_balance` and the reason `WALLET_DEBT`
- [x] 2.2 payment: debt from the ledger sum
- [x] 2.3 identity: blocker for the request and the erasure sweeper

## 3. Buyer app

- [x] 3.1 Text for `WALLET_DEBT` on the privacy page

## 4. Verification

- [x] 4.1 `openspec validate wallet-debt-blocks-deletion --strict` and `spec_sync.py wallet-debt-blocks-deletion --strict`
- [ ] 4.2 The e2e scenario green on a feature env
