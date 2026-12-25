## Why

Tests written against the current specs left four open points, now decided by the owner:

- A variant price had no maximum, while the listing price stops at 1,000,000,000,000. The seller form named neither a variant price nor a variant stock that is too high.
- The users page of the admin app showed an erased account as active and offered a status form that `identity` refuses.
- The erasure of a user deletes the favourites and helpful votes, but the count of the listing and of the review stays. No spec said so.
- `GetDemandForecast` used a higher safety factor for a service level below 0.90 (1.65) than for 0.90 (1.28).

## What Changes

- `CreateListing` and `UpdateListing` refuse a variant price above the maximum of the listing price.
- The variant stock keeps the limit that `listing` already has for every stock, 2,147,483,647. It is now specified and tested for variants.
- The listing form and `saveListingAction` refuse both, with a Vietnamese message at the field.
- The users page shows "Đã xóa" for an erased account and no status form.
- The spec of the erasure in `engagement` says that both counts stay.
- `GetDemandForecast` refuses a service level below 0.90. 0 still means 0.95.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `listing-stock-edits`, `ui-seller`, `admin-user-enforcement-ui`, `engagement-user-erasure`, `analytics-demand-forecast`

## Impact

`listing`, `analytics`, `apps/seller`, `apps/admin`; a test only in `engagement`. In `contracts` only the comment of
`GetDemandForecastRequest.service_level` changes. No migration, event or configuration change. No caller sends a service level
below 0.90: the seller app leaves it unset.

## Non-goals

- The refusal of a status change of an erased account: `identity` already has it (`identity-erased-account-guards`).
- The status filter of the users page does not offer the erased status.
- The maximum of the listing price and of the base stock in the seller form. `listing` refuses both.
- An upper limit for the service level.

## Non-functional requirements

- Every new check reads only the request, before any write, audit event or Redis read.

## Data classification

No new data is collected, stored, logged or sent. The counts that stay after an erasure are numbers without a user id.

## Threat model

- A tampered form changes nothing: `listing` checks the same limits on the seller path and on the admin path.
- Authorization is unchanged and still runs before the new checks.
- The page only hides the status form; `identity` refuses the change of an erased account.
