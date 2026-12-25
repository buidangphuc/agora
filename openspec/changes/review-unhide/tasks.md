## 1. Tests first

- [ ] 1.1 e2e scenario: an admin shows a hidden review again
- [ ] 1.2 Red tests of the contract, `engagement`, the gateway, `analytics`, the feature definitions and the admin app

## 2. Services

- [ ] 2.1 Contract, audit catalogue and stubs
- [ ] 2.2 `engagement`: the two RPCs, the event and the times after the lock
- [ ] 2.3 Gateway routes and scope
- [ ] 2.4 `analytics`: the fact `review_unhidden`

## 3. Features

- [ ] 3.1 `item_popularity@v3`, `als_interactions@v4`, the lock and the golden dataset
- [ ] 3.2 Readers: recsys, ai, GitOps, e2e versions

## 4. Admin app

- [ ] 4.1 The view "Đã ẩn" and the dialog "Hiện lại đánh giá"

## 5. Docs and verification

- [ ] 5.1 READMEs and `FEATURES.yaml`
- [ ] 5.2 Tests of the touched packages, `ci_local.sh specs features proto`
- [ ] 5.3 e2e `test_review_moderation.py` on a feature env, and once an export and a feature run after an unhide
