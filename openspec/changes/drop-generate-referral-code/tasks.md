## 1. Referral page of the buyer app

- [ ] 1.1 Red tests: without a code the page shows the text and the disabled invite button, and offers no button that creates a code
- [ ] 1.2 Remove `GenerateReferralCodeButton`, `ensureReferralCodeAction` and `createReferralCode` with their tests

## 2. Verification

- [ ] 2.1 `apps/buyer/FEATURES.yaml`: remove `account.generating-a-code`, drop the generate lines of `account.referral` and name the tests
- [ ] 2.2 `openspec validate --strict`, `spec_sync.py --strict`, buyer Vitest of the referral files, `tsc` and lint
