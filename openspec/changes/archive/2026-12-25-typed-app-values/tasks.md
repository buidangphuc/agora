## 1. Reason codes (identity, gateway, buyer, admin)

- [x] 1.1 Red tests: reasons of the password change, the registration and the deletion; every reason at the gateway
- [x] 1.2 Reasons in the error table of `identity`; the gateway forwards all of them; rows in `refusal-reasons.json`
- [x] 1.3 Red tests and texts by reason in the buyer app and the admin app

## 2. Audit catalogue

- [x] 2.1 `audit-catalogue.json`, red tests in `auditx`, `audit`, `contracts` and the admin app
- [x] 2.2 Constants in `auditx` and in every service; the refusal in `audit`
- [x] 2.3 Selects and Vietnamese labels on `/admin/audit`

## 3. Referral, search and seller filter

- [x] 3.1 `ReferralRewardReason`, the CHECK and the label of the reward
- [x] 3.2 Allowed filter keys and the limits of a saved search
- [x] 3.3 Price bounds and tag labels from the index to the buyer app; `facet-groups.json`
- [x] 3.4 The status filter from one table

## 4. Payout bank and tracking

- [x] 4.1 `payout-banks.json`, the refusal in `payment` and the bank name in both apps
- [x] 4.2 Names of the payment method and the shipping tier in the buyer app, the collector and the seed

## 5. Unknown statuses and result codes

- [x] 5.1 Red tests and mappers for user, payout, dispute and report
- [x] 5.2 Codes in the results of the moderation and the labelling action

## 6. Verification

- [x] 6.1 README of each unit, `FEATURES.yaml` entries
- [x] 6.2 `openspec validate --strict` and `spec_sync.py --strict`
