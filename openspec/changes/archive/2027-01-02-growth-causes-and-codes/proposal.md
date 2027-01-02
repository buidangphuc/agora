## Why

The apps guess the cause of a refusal from a gRPC code or type the limits themselves: the lowest ad bid, the age limit of a referral. A voucher code has no form, a flash sale takes any variant id, and the status columns of promotion accept any text. This is package BE-GROWTH of `plans/ui-system/plan.md`.

initiative: ui-system

## What Changes

- One `ErrorInfo` reason per cause in promotion and referral, with the limit as metadata.
- `ListMyAdCampaigns` sends the bid and budget limits, `GetMyReferral` the redeem age limit, a voucher preview below the minimum spend `min_spend`.
- A voucher code is `[A-Z0-9]{3,32}` in the service and the table; the welcome code loses its hyphen.
- A flash sale refuses a variant that is not of the listing.
- Migration `0006` of promotion cleans the rows and adds the CHECKs. It changes stored codes: `NU-XXXX` becomes `NUXXXX` and `SUMMER-10` becomes `SUMMER10`, so the old text is then `CODE_NOT_FOUND`; codes that would collide (`SAVE-10` and `SAVE_10`), are too short or too long become `V` and a hash.
- **BREAKING**: `VOUCHER_NOT_SAVABLE` and `VOUCHER_NOT_DELETABLE` are gone (`VOUCHER_INACTIVE`, `VOUCHER_ENDED`, `VOUCHER_OF_SHOP`, `VOUCHER_BOUND`), and `NOT_ELIGIBLE` covers only an account that is too old.

## Capabilities

### New Capabilities

- `growth-refusal-causes`: reasons, limits, code form and status checks of promotion.

### Modified Capabilities

- `my-vouchers`, `promotion-admin-vouchers`, `referral-service`: the split reasons.

## Impact

`contexts/growth` (promotion, referral, migrations/promotion), `contracts/platform/{promotion,referral}` and their shape tests, `contracts/testdata/refusal-reasons.json`.

## Non-goals

The words of the new reasons (WORDS), the forms of the apps, the order side of a voucher quote.

## Non-functional requirements

- A reason adds no query. The variant check uses the listing read that the campaign already makes, one more read only for an admin call without a key that names a variant.
- No refusal, log line or metadata holds a user id or a value of another user.

## Data classification

No new personal data. The metadata of a refusal holds limits, prices and the counters of the caller's own campaign or of a voucher that the caller may edit.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Vouchers of others | Information disclosure: a reason tells that a voucher of another buyer exists | Such a voucher stays `NOT_FOUND` |
| Limits | Information disclosure | Only limits that every seller or invited buyer meets are sent |
| Flash sale | Tampering: a campaign on a variant of another listing | The service compares the variant with the listing |
