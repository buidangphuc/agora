## 1. Tests first

- [x] 1.1 e2e scenario "The limit holds from the cart to the cancel"
- [x] 1.2 Red tests of the contract, `promotion`, `order` and the three apps

## 2. Contract

- [x] 2.1 `per_buyer_limit`, `buyer_remaining`, `buyer_id`, reason `buyer_limit`

## 3. Services

- [x] 3.1 `promotion`: migration `0010_flash_buyer_limit`, create, edit, reserve, active sale, erasure
- [x] 3.2 `order`: sum per campaign, buyer in the reserve, refusal `FLASH_BUYER_LIMIT`

- [ ] 3.3 `gateway`: forward `allowed` of `FLASH_BUYER_LIMIT`, drop all other metadata

## 4. Apps

- [x] 4.1 Admin create and edit form, seller form
- [x] 4.2 Buyer product page and checkout

## 5. Docs

- [x] 5.1 READMEs, `FEATURES.yaml`

## 6. Verification

- [x] 6.1 Tests of the touched packages, `tsc` and lint of the apps, `ci_local.sh specs features proto`
- [ ] 6.2 e2e `test_flash_buyer_limit.py` on a feature env
