## 1. Tests first

- [x] 1.1 Tests of "An admin stops a self-made reward end to end" in `order`, `referral` and `audit`; no e2e scenario
- [x] 1.2 Red tests of the contract, `auditx`, `referral`, `notification`, `gateway`, `apps/admin` and `apps/buyer`

## 2. Contract

- [x] 2.1 `REFERRAL_REWARD_STATUS_HELD`, `ReferralHoldSignal`, `ReferralRewardResolution`, `ListHeldRewards`, `ResolveHeldReward`
- [x] 2.2 Audit action `referral.reward_resolve` and target type `referral_reward`

## 3. Services

- [x] 3.1 Migration `0005_reward_review`; seller and total of the order
- [x] 3.2 Signals in the sweep, settings, returns, erasure
- [x] 3.3 List and resolve with the audit gate; `UPSTREAM_AUDIT_ADDR` in compose and `units.yaml`
- [x] 3.4 Gateway forwarder and policy
- [x] 3.5 Consumer of `referral.events` in `notification`

## 4. Apps

- [x] 4.1 Tab "Thưởng giới thiệu" in `/admin/cases`
- [x] 4.2 "Đang xem xét" on `/account/referral`

## 5. Docs

- [x] 5.1 READMEs, context map, data architecture, `FEATURES.yaml`

## 6. Verification

- [x] 6.1 Tests of the touched packages, `tsc` and lint of both apps, `ci_local.sh specs features repo proto tdd`
- [x] 6.2 `TestAppAuditsTheVoidOfAHeldReward` of `referral` green
