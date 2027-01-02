## Why

Each app keeps its own map from a refusal reason to words, many reasons have none, and the same reason reads differently in two apps. The services now send reasons and facts that no screen can put into words.

initiative: ui-system (wave R3a, WORDS)

## What Changes

- `packages/web/contract` holds Vietnamese and English words for every refusal reason that an app reads, with a variant per reader, filled from the metadata.
- `refusalText` and `errorText` turn an error into words, and the four apps use them in place of their own maps.
- Words for the reason codes of the forms, the order saga detail, the shipping zone and the brand, origin and weight of a listing.
- The rows of `listing` and `search` that a screen can receive name their readers; the identity rows that staff of shipping can hit name `shipping`.
- Each sentence is checked against the code that raises its reason. The staff audience leaves `DOCUMENT_MISMATCH` and `DOCUMENT_NOT_UPLOADED`, and the seller joins `LISTING_UNAVAILABLE`.

## Capabilities

### Modified Capabilities

- `refusal-contract`
- `seller-marketing-hub`

## Impact

`contracts/testdata/refusal-reasons.json`, `packages/web/contract`, `apps/buyer`, `apps/seller`, `apps/admin`, `apps/shipping`.

## Non-goals

- Shared words for refusals without a reason (permission, session), and the numbers that the apps' own form checks type.

## Non-functional requirements

- No new call. A refusal is looked up in a table that is part of the web bundle.
- The words exist for both languages; a missing one turns a test red.

## Data classification

No new personal data. The words show limits, amounts and dates of the caller and a SKU of the seller.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Server text of an error | Information disclosure: an internal message reaches a screen | Words come only from the table; an unknown reason gets the generic text |
| A metadata value | Tampering: a crafted value becomes markup | Values are formatted as text and rendered by React; numbers and dates that cannot be read are dropped |

## Rollout and rollback

Released once with the apps of the same pull request. No production, no real data; a fault is fixed forward.
