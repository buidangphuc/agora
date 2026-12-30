## 1. Tests first

- [x] 1.1 e2e scenario: an admin shows a hidden review again
- [x] 1.2 Red tests of the contract, `engagement`, the gateway, `analytics`, the feature definitions and the admin app

## 2. Services

- [x] 2.1 Contract, audit catalogue and stubs
- [x] 2.2 `engagement`: the two RPCs, the event and the times after the lock
- [x] 2.3 Gateway routes and scope
- [x] 2.4 `analytics`: the fact `review_unhidden`

## 3. Features

- [x] 3.1 `item_popularity@v3`, `als_interactions@v4`, the lock and the golden dataset
- [x] 3.2 Readers: recsys, ai, GitOps, e2e versions

## 4. Admin app

- [x] 4.1 The view "Đã ẩn" and the dialog "Hiện lại đánh giá"

## 5. Docs and verification

- [x] 5.1 READMEs and `FEATURES.yaml`
- [x] 5.2 Tests of the touched packages, `ci_local.sh specs features proto`
- [x] 5.3 e2e `test_review_moderation.py`; the export and the feature run after an unhide were not tried by hand (`BACKLOG.md`)
