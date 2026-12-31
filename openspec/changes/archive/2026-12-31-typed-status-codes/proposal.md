## Why

- The status reason of an account and the decision of a KYC review travel as free words; `verification` accepted eight aliases.
- Referral refusals and the locked account have no reason code, and referral sends Vietnamese sentences.

## What Changes

- `SetUserStatus` reads `reason`; `ReviewKyc` reads `review_decision`. The text fields of the two requests are no longer read.
- `AdminUser.status_change_reason`, `UserStatusChanged.reason` and `ConsentRecord.consent_source` are filled. The old texts stay filled.
- Referral refusals and the locked account carry a reason and an English message; the buyer app has the Vietnamese texts.
- An unknown stored KYC status is an error.
- The refusal table covers `promotion`, `referral`, `verification` and the `.platform` domains.

## Capabilities

### Modified Capabilities
- `admin-user-enforcement-ui`
- `frontend-referral-invite`
- `identity-service-runtime`
- `kyc-audit`
- `login-enforcement`
- `referral-service`
- `typed-app-values`
- `user-enforcement`

## Impact

`identity`, `verification`, `referral`, `promotion` (two status constructions), the admin and buyer apps, e2e support. No table and no field changes. Deploy the apps with the services.

## Non-goals

- Removing the deprecated text fields.
- A value of `UserStatusReason` for an expired suspension.

## Non-functional requirements

- No new call, query or stored value.

## Data classification

No personal data is added, read or stored.

## Threat model

- No new RPC, caller or permission.
- A caller cannot name the two employment reasons, which would make an account look like ended staff.
- The locked refusal has one reason for suspended and banned, so it still tells neither the status, the reason nor the end time.
