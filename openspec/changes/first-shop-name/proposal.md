## Why

A new seller starts as "Shop #" plus a part of the id. Buyers see that label on every listing until the seller finds the shop page and sets a name.

## What Changes

- The onboarding screen asks for "Tên shop". The field is required and filled with "Shop " plus the display name of the account when there is one.
- `acceptSellerTerms` checks the name before it asks for the seller role, and saves it with the new token before the redirect.
- When only the name fails, the seller still enters the seller centre, and the card "Bắt đầu bán hàng" shows the step "Đặt tên gian hàng".

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-onboarding-ui`: the shop name.

## Impact

`apps/seller` only. `UpsertStorefront`, `GetStorefront` and `GetMyAccount` exist already. No contract, migration or setting.

## Non-goals

- A name for someone who becomes a seller only through the API: the label "Shop #" stays.
- A check that a shop name is unique. There is none on the shop page either.

## Decisions

- The seller types the name instead of an event setting it: the seller sees it, and `listing` needs no call to `identity`.
- The name is saved in the same server action. The browser holds the old token until the redirect, so a second call from the screen would be refused.
- The stored shop is read first, because the save replaces all of it. An account that had a shop before keeps its banner and tagline.

## Non-functional requirements

- Performance: one read for the suggestion, with a limit of 2 seconds; without an answer the field is empty.
- Availability: a failure of `listing` does not stop the onboarding.

## Data classification

The shop name is public. The display name of the account is personal: it is only shown to its owner as a suggestion and becomes public when the seller keeps it in the name. The field says that buyers see the name.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Shop of another seller | Tampering: the form names another shop | the seller id is the principal, `listing` checks it against the token |
| Session token | Information disclosure to the browser | the new token stays in the server action |
| Shop name | Tampering: control characters or a very long text | the same rule as the shop page, on the server before the role is granted |
