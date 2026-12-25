## 1. Tests first

- [x] 1.1 e2e scenarios for an expired and a below-minimum voucher in the cart dialog and at checkout
- [x] 1.2 Red tests of the contract, `enumtext`, `promotion`, `order`, the web contract and the buyer app

## 2. Contract and services

- [ ] 2.1 `voucher_refusal.proto`, the two `refusal` fields, `reason` deprecated
- [ ] 2.2 `enumtext`
- [ ] 2.3 `promotion` answers every refusal with a value
- [ ] 2.4 `order` passes the refusal on and adds its own

## 3. Buyer app

- [ ] 3.1 `voucherRefusalText` in the web contract package
- [ ] 3.2 Both voucher dialogs, the preview action and the gateway wrappers

## 4. Docs

- [ ] 4.1 READMEs and `FEATURES.yaml` of `promotion`, `order` and `buyer`

## 5. Verification

- [ ] 5.1 Tests of the touched packages, `tsc` and lint of the buyer app
- [x] 5.2 `ci_local.sh specs features repo proto tdd`
- [ ] 5.3 e2e `test_d2_cart_page.py` and `test_d2_checkout_flow.py` on a feature env
