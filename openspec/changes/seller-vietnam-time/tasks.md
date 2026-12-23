## 1. Shared time pair

- [x] 1.1 Red tests: parse and format under UTC, America/Los_Angeles and Asia/Ho_Chi_Minh
- [x] 1.2 `parseVnDateTimeLocal` and `toVnDateTimeLocal` in `@fe-platform/contract/date-time`, re-exported by the seller and admin apps
- [x] 1.3 Admin campaign, voucher and suspension forms use the pair

## 2. Seller marketing

- [x] 2.1 Red tests: exact instants from both forms and rows with the hour, from a Los Angeles browser
- [x] 2.2 Parser and labels in both forms, `formatDateTime` in both lists

## 3. Plan message and KYC reason

- [x] 3.1 Red tests: four outcomes of a subscription, returned plan id, warning toast, three reason codes
- [x] 3.2 `planId` in the subscription view, `subscribeAction` data, toast texts, `document_type_invalid` text
- [x] 3.3 Period end as the Vietnam day on the plans page and in both dialogs; a lapsed plan is not announced as a scheduled downgrade

## 4. Verification

- [x] 4.1 [e2e] scenario: "Voucher times typed in another time zone are Vietnam time" written and collected
- [ ] 4.2 [e2e] scenario: "Voucher times typed in another time zone are Vietnam time" green on a feature env
- [x] 4.3 `openspec validate --strict`, `spec_sync.py --strict`, FEATURES.yaml entries, READMEs
