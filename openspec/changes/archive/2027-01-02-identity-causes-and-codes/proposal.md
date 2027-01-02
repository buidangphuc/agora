## Why

Identity and verification refused calls with a gRPC code and no reason, so the apps guessed the cause. The delivery phone and address texts were stored as typed, and several code columns had no CHECK.

initiative: ui-system (wave R1, BE-IDENTITY)

## What Changes

- Every refusal for a state or a limit carries one `ErrorInfo` reason per cause, with the limit or the retry time as metadata.
- The delivery phone follows the login rule, mobile numbers only, stored as `+84`. Recipient name is at most 80 and street at most 200 characters, without control characters.
- CHECK constraints for the code and text columns, in migrations that clean old rows first.

## Capabilities

### New Capabilities

- `identity-refusal-causes`: the reasons of the identity refusals and the code CHECKs.

### Modified Capabilities

- `address-administrative-units`: phone and text rules of an address.
- `kyc-documents`: reasons of the upload and review refusals.

## Impact

`contexts/identity` (identity, verification, migrations), `contracts/testdata/refusal-reasons.json`. No `.proto` change. Order copies of an address keep their stored values.

## Non-goals

- Words for the new reasons in the apps (package WORDS) and the address form (BUYER-FORMS).
- Screening the display name for contact details.

## Non-functional requirements

- No new query on a request path; a refusal costs what it cost before.
- The migrations run on the dev data: rows are mapped or removed before a CHECK is added.
- Reasons and metadata hold no personal data.

## Data classification

personal data: phone, recipient name and street of an address. No new field and no new log line.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Existence of an account | Information disclosure through a new reason | Login, registration and password reset keep their answers for unknown accounts; `retry_at` depends only on the identifier sent, and the reset queue reason is the same for every identifier |
| Address data | Tampering: control or direction characters in a label | Refused by the service, control characters also by the table |
| Staff state | Information disclosure to a caller without the permission | The reasons are sent only after the scope check |
