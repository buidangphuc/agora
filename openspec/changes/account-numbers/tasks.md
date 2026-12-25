## 1. E2E track (e2e)

- [ ] 1.1 [e2e] capability: account-statistics scenario: `Account numbers: New accounts and answers reach the admin`

## 2. Backend

- [ ] 2.1 Contract `GetAccountStats`
- [ ] 2.2 identity: weekly count and consent counts, scope and bounds
- [ ] 2.3 gateway: route and admin policy

## 3. Admin app

- [ ] 3.1 Column "Tài khoản mới" and the share in the retention panel
- [ ] 3.2 Panel with the accounts of the span and the consent rate

## 4. Verification

- [ ] 4.1 `openspec validate account-numbers --strict` and `spec_sync.py account-numbers --strict`
- [ ] 4.2 The e2e scenario green on a feature env
