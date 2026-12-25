## 1. Tests first

- [ ] 1.1 e2e scenario "An admin voids the reward of an order in the inviter's own shop"
- [ ] 1.2 Red tests of the contract, `auditx`, `referral`, `notification`, `gateway`, `apps/admin` and `apps/buyer`

## 2. Contract

- [ ] 2.1 `REFERRAL_REWARD_STATUS_HELD`, `ReferralHoldSignal`, `ReferralRewardResolution`, `ListHeldRewards`, `ResolveHeldReward`
- [ ] 2.2 Audit action `referral.reward_resolve` and target type `referral_reward`

## 3. Services

- [ ] 3.1 Migration `0005_reward_review`; seller and total of the order
- [ ] 3.2 Signals in the sweep, settings, returns, erasure
- [ ] 3.3 List and resolve with the audit gate; `UPSTREAM_AUDIT_ADDR` in compose and `units.yaml`
- [ ] 3.4 Gateway forwarder and policy
- [ ] 3.5 Consumer of `referral.events` in `notification`

## 4. Apps

- [ ] 4.1 Tab "Thưởng giới thiệu" in `/admin/cases`
- [ ] 4.2 "Đang xem xét" on `/account/referral`

## 5. Docs

- [ ] 5.1 READMEs, context map, data architecture, `FEATURES.yaml`

## 6. Verification

- [ ] 6.1 Tests of the touched packages, `tsc` and lint of both apps, `ci_local.sh specs features repo proto tdd`
- [ ] 6.2 e2e `test_referral_review.py` on a feature env
