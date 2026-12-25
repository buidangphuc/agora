## 1. Tests first

- [ ] 1.1 e2e scenario "A buyer saves a voucher, uses it, and an admin deletes it"
- [ ] 1.2 Red tests of the contract, `promotion`, `gateway` and `apps/buyer`

## 2. Contract

- [ ] 2.1 `SaveVoucher`, `UnsaveVoucher`, `Voucher.saved`

## 3. Services

- [ ] 3.1 Migration `0008_voucher_saves`, save, unsave, list, erasure
- [ ] 3.2 Gateway forwarders

## 4. Buyer app

- [ ] 4.1 Save button on the voucher card, with the way through login
- [ ] 4.2 Own and saved vouchers in the cart dialog; the checkout slots follow the scope

## 5. Docs

- [ ] 5.1 READMEs, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 Tests of the touched packages, `tsc` and lint of the buyer app, `ci_local.sh specs features proto`
- [ ] 6.2 e2e `test_saved_vouchers.py` on a feature env
