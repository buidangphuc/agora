## 1. Tests first

- [ ] 1.1 e2e scenario "The limit holds from the cart to the cancel"
- [ ] 1.2 Red tests of the contract, `promotion`, `order` and the three apps

## 2. Contract

- [ ] 2.1 `per_buyer_limit`, `buyer_remaining`, `buyer_id`, reason `buyer_limit`

## 3. Services

- [ ] 3.1 `promotion`: migration `0010_flash_buyer_limit`, create, edit, reserve, active sale, erasure
- [ ] 3.2 `order`: sum per campaign, buyer in the reserve, refusal `FLASH_BUYER_LIMIT`

## 4. Apps

- [ ] 4.1 Admin create and edit form, seller form
- [ ] 4.2 Buyer product page and checkout

## 5. Docs

- [ ] 5.1 READMEs, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 Tests of the touched packages, `tsc` and lint of the apps, `ci_local.sh specs features proto`
- [ ] 6.2 e2e `test_flash_buyer_limit.py` on a feature env
