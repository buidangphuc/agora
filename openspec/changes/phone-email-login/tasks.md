## 1. E2E track (e2e)

- [ ] 1.1 [e2e] capability: auth scenario: `Phone login: A buyer signs in with the phone number and with the confirmed address`
- [x] 1.2 `Login back-off: The gateway slows a guesser down` is proven by the tests of `identity` and `gateway`; no e2e scenario
- [x] 1.3 `Login enforcement: A suspended seller is back after the sweep without a login` is proven by the tests of `identity` and `listing`; no e2e scenario
- [ ] 1.4 [e2e] capability: user-display-name scenario: `Display name: A buyer sets a name that others see`
- [x] 1.5 `unique_username()` returns a unique phone number; the helpers, page objects and test data send the new fields

## 2. Contract

- [x] 2.1 Red descriptor tests, then `identifier`, `phone`, `display_name`, `account_label`, `login_hint` and `UpdateMyProfile`; `username` is reserved

## 3. identity

- [x] 3.1 Migration 0004: `login_throttle` and the index on due suspensions
- [x] 3.2 Migration 0005: `users.phone`, `users.display_name`, unique phone and confirmed address, `username` dropped
- [x] 3.3 Normalisation of phone numbers, identifiers and display names
- [x] 3.4 `Register`, `Login`, `RequestPasswordReset`, `CreateLabeler` and the seed admin use the identifier
- [x] 3.5 `ConfirmEmail` refuses an address that another account confirmed
- [x] 3.6 Login back-off
- [x] 3.7 Sweep of expired suspensions, purge of the throttle rows
- [x] 3.8 `UpdateMyProfile`, `GetMyAccount`, public profile, admin list, hand-off label, erasure and export
- [x] 3.9 A password over 72 bytes is refused at sign-up and at password change
- [x] 3.10 README and FEATURES.yaml

## 4. gateway

- [x] 4.1 Route for `UpdateMyProfile`

## 5. Web

- [x] 5.1 Shared credential form: `identifier` and `phone`, the password limit
- [x] 5.2 buyer: login, sign-up, forgotten password, display name on the security page
- [x] 5.3 seller and admin: login; admin: user list and labeler form
- [x] 5.4 The hand-off page shows the account label

## 6. Seed and settings

- [x] 6.1 `tools/seed` and `SEED_ADMIN_EMAIL`

## 7. engagement and chat

- [x] 7.1 The author of a review and the sender of a message have their display name; settings, policies, context map

## 8. Verification

- [x] 8.1 `openspec validate phone-email-login --strict` and `spec_sync.py phone-email-login --strict`
- [ ] 8.2 The two e2e scenarios green on a feature env
