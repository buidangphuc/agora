## 1. Tests first

- [x] 1.1 e2e scenario "A shared link is reused, deleted by its owner, and the invite stays"
- [x] 1.2 Red tests of the store, the service, the RPCs, the gateway and the buyer app

## 2. Service

- [x] 2.1 `ListMyShareLinks` and `DeleteShareLink` in the contract
- [x] 2.2 Migration `0006_share_link_lifecycle`, key, reuse, use time, erasure
- [x] 2.3 Daily job
- [x] 2.4 Gateway forwarder

## 3. Buyer app

- [x] 3.1 Section "Link đã chia sẻ" with a delete dialog

## 4. Docs

- [x] 4.1 READMEs and `FEATURES.yaml`

## 5. Verification

- [x] 5.1 Tests of the touched packages, `tsc` and lint of the buyer app, `ci_local.sh specs features repo proto tdd`
- [ ] 5.2 e2e `test_share_links.py` on a feature env
