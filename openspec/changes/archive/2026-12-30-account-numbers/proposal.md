## Why

The admin app counts sign-ups from browser beacons. A beacon can be forged and is missing for everybody who refuses analytics, so nobody knows how many accounts exist. Nobody can see either how many signed-in users accept personalisation, although `consents` holds both answers.

## What Changes

- `AccountAdminService.GetAccountStats` (admin only) returns the new accounts of each week and the latest personalisation answers, counted in the database of `identity`.
- The gateway forwards it behind the scope `admin`.
- The retention panel of the cockpit shows the new accounts next to the cohort size, and the share that analytics sees. A new panel shows the accounts of the span and the consent counts with the rate.

## Capabilities

### New Capabilities
- `account-statistics`: the counts and who may read them.

### Modified Capabilities
- `admin-insights-panels`: the new column and the new panel.

## Impact

`contracts/platform/identity/v1` (one RPC), `identity`, `gateway`, the admin app. No migration, event or setting.

## Non-goals

- A rate for visitors without an account, and copying a cookie answer to an account at login.
- Changing the retention cohorts: their activity exists only for people who allow analytics.

## Decisions

- Counted in `identity_db`, not from `UserRegistered`: both are written in one transaction, so the number is the same, cannot be forged and covers old accounts.
- Weeks start on Monday 00:00 in Vietnam (`vntime`), as the retention cohorts do.
- Accounts of admins and labelers are left out of both counts. An erased account stays in the sign-ups, because its row and creation time stay, and leaves the consent counts.
- The rate divides by the users who answered. Under 20 answers the panel shows no rate.

## Non-functional requirements

- Two aggregate queries per page view of an admin, over `users` and `consents`. At most 26 weeks.
- A failure of `identity` leaves the cohorts on the page.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| weekly counts, consent counts | response to an admin | aggregate, no personal data | see the real growth and the consent rate | not stored |

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Business numbers | Information disclosure to a user without the scope | `admin` is checked at the gateway and again in `identity` |
| Sign-up count | Tampering with forged beacons | The count reads the accounts, not the beacons |
| Consent of one person | Information disclosure through a small count | Only admins see it, and they can already look up accounts; no id is returned |
