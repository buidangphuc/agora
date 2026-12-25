## 1. Tests first

- [ ] 1.1 e2e: the deletion in the scenario "A buyer saves a voucher, uses it, and an admin deletes it"
- [ ] 1.2 Red tests of the contract, `auditx`, `audit`, `promotion`, `gateway` and `apps/admin`

## 2. Contract

- [ ] 2.1 `DeleteVoucher`
- [ ] 2.2 Audit action `voucher.delete`

## 3. Services

- [ ] 3.1 Migration `0009_voucher_archive`, delete or archive under the row lock, refused reservations
- [ ] 3.2 Gateway forwarder and policy

## 4. Admin app

- [ ] 4.1 "Xoá voucher" in the list and on the voucher page

## 5. Docs

- [ ] 5.1 READMEs, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 Tests of the touched packages, `tsc` and lint of the admin app, `ci_local.sh specs features proto`
- [ ] 6.2 e2e `test_saved_vouchers.py` on a feature env
