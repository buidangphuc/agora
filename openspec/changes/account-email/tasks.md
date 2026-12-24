## 1. E2E track (e2e)

- [x] 1.1 [e2e] capability: auth scenario: `Account email: A registered address is confirmed through the mailed link`
- [x] 1.2 [e2e] capability: identity-account-deletion scenario: `Account email: The address of an erased account is gone from both databases`
- [ ] 1.3 [e2e] capability: ui-account scenario: `Account email: A new buyer confirms the address from the mailed link`

## 2. Contract

- [x] 2.1 Red descriptor tests, then the email fields, the four calls and `AccountMailRequested`

## 3. identity

- [x] 3.1 Migration 0002, address rules, `Register` with an address
- [x] 3.2 `SetMyEmail`, `ResendEmailVerification`, the mail cap
- [x] 3.3 `IssueAccountMail` with the scope `identity.mail`, `ConfirmEmail`
- [x] 3.4 A password change or reset cancels an unconfirmed address
- [x] 3.5 Purge, erasure, export, `GetMyAccount`
- [x] 3.6 README and FEATURES.yaml

## 4. notification

- [x] 4.1 `internal/mail`: templates, sender port, mock adapter, migration 0002
- [x] 4.2 Consumer group `notification.account-mail` with its own dead-letter topic
- [x] 4.3 Erasure and the 24-hour limit of `mock_mails`
- [x] 4.4 README and FEATURES.yaml

## 5. gateway

- [x] 5.1 Routes for `SetMyEmail`, `ResendEmailVerification` and `ConfirmEmail`; `AccountMailService` stays unrouted

## 6. Infrastructure and docs

- [x] 6.1 Topic list, topic job, compose, GitOps values, `CONTEXT_MAP.md`, ADR-0010

## 7. buyer

- [ ] 7.1 Email field in the sign-up form
- [ ] 7.2 Email block on `/account/security`
- [ ] 7.3 Page `/verify-email`
- [ ] 7.4 `pageLocationFor` drops the fragment on every path
- [ ] 7.5 README and FEATURES.yaml

## 8. Verification

- [ ] 8.1 `openspec validate account-email --strict` and `spec_sync.py account-email --strict`
- [ ] 8.2 The three e2e scenarios green on a feature env
