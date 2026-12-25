## 1. E2E track (e2e)

- [x] 1.1 [e2e] capability: ui-account scenario: `Password reset: A buyer sets a new password from the mailed link`
- [x] 1.2 [e2e] capability: auth scenario: `Password reset: An unknown username gets the same answer as a known one and no mail`

## 2. Contract

- [x] 2.1 Red descriptor tests, then the purpose `RESET_PASSWORD` and the empty `RequestPasswordResetResponse`

## 3. identity

- [x] 3.1 Migration 0003, `CreateResetMail` with the cap, the reset token of `IssueAccountMail`
- [x] 3.2 `RequestPasswordReset` answers before the lookup; the worker as a lifecycle component
- [x] 3.3 `ResetPassword` checks the token before it hashes
- [x] 3.4 `PASSWORD_RESET_EXPOSE_TOKEN` and its tests are gone
- [x] 3.5 README and FEATURES.yaml
- [x] 3.6 `ResetPassword` refuses more than 72 bytes; a password change ends the reset links

## 4. notification

- [x] 4.1 Text of the reset mail

## 5. gateway

- [x] 5.1 Routes for `RequestPasswordReset` and `ResetPassword`

## 6. Web

- [x] 6.1 buyer: link on the login page, pages `/forgot-password` and `/reset-password`
- [x] 6.2 seller: link on the login page
- [x] 6.3 README and FEATURES.yaml of the web apps

## 7. Verification

- [x] 7.1 `openspec validate password-reset-by-email --strict` and `spec_sync.py password-reset-by-email --strict`
- [ ] 7.2 The two e2e scenarios green on a feature env
