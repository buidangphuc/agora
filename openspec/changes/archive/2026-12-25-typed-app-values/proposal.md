## Why

Several values with a fixed set travelled as free text between the services and the apps. The two sides compared words, so they
drifted apart, and an unknown value became an empty result or a normal state:

- The admin app looked for "old" or "current" in a message that `identity` never sends. A wrong current password looked like a lost
  session. The reasons that block an account deletion reached the buyer as an English sentence.
- The audit log stored any action and target type, and an admin had to type them exactly.
- The reward history showed `invitee_first_order`. The filters of the search page showed "Den nham" for "Màu Đen Nhám".
- A price range travelled as the text "0-100000" that the app parsed, and its count left out a price that its link included.
- Search answered a misspelt filter with zero results. The status filter of the seller listed three of six statuses.
- `payment` debited a payout to any bank code. The buyer app tracked the payment method as "1".

## What Changes

- `identity` sends reason codes for a wrong current password, an outdated terms or privacy version, an invalid email and each
  blocker of a deletion. The gateway forwards every reason instead of the first one.
- `audit` refuses a name outside the catalogue. The names are constants of `auditx`; both filters of the admin page are selects.
- The contract gets `ReferralRewardReason`, the label and the price bounds of a facet bucket, and `ShippingTier`.
- `search` refuses an unknown filter key and applies the price range of a saved search.
- The seller filters by every listing status.
- `payment` refuses an unknown bank before the debit. The seller app and the admin app name the bank.
- The collector keeps only the names of `PaymentMethod` and `ShippingTier`.
- An unknown user, payout, dispute or report status is shown as unknown.

**BREAKING**: a wrong current password in `ChangePassword` is `PERMISSION_DENIED` instead of `UNAUTHENTICATED`. `ReferralReward.reason`
is deprecated and empty.

## Capabilities

### New Capabilities
- `typed-app-values`

### Modified Capabilities
- `admin-eval-labeling-ui`, `audit-query-contract`, `audit-viewer-ui`, `edge-tracking-collector`, `frontend-account-privacy`, `ui-discovery`

## Impact

`contracts`, `packages/go/pkg/auditx`, `packages/web` (contract, analytics), `identity`, `audit`, `referral`, `search`, `payment`,
`gateway`, the three apps, and the constants in every service that writes an audit event. One migration in `referral` (a CHECK on
the reason). The search index gets two keyword fields; listings indexed before have no labels until a replay of `listing.events`.

## Non-goals

- Field errors of the evaluation forms: `eval` and `identity` send no field, and the admin app checks the same rules first.
- A CHECK on `payout_requests.bank_code`: the service refuses the code before the write.
- `QueryAuditLog` keeps answering an unknown name with an empty page; the admin app does not send one.

## Non-functional requirements

- Every new refusal reads only the request, before any write, debit, audit event or index read.
- The labels cost two terms aggregations per search on flat keyword fields, limited to 400 buckets each.

## Data classification

No new personal data. A reason code names the kind of an obligation and carries no amount and no count. The gateway drops the metadata of
a reason.

## Threat model

- A client that sends an unknown bank, filter, audit name or checkout value is refused or its value is dropped at the service or the edge.
- `CURRENT_PASSWORD_WRONG` is sent only to the signed-in owner of the account, so it tells nobody else whether an account exists.
- Authorization is unchanged and still runs before the new checks.
