## Why

Review photos are pasted links, a dispute has one free text and no evidence, the delivery phone and several texts have no
rule in the form, and the buyer app types values that the backend decides.

initiative: ui-system (round R3b, BUYER-FORMS)

## What Changes

- One picture upload for review and dispute, with progress, retry and removal.
- The review form limits the comment; the dispute form sends a reason code, a note and evidence.
- Review pictures and dispute evidence are shown by the addresses of the store.
- The address form limits name and street and takes mobile numbers only; questions, collections and saved searches have their limits, and a saved search keeps its filters.
- Values typed in the app come from the backend; filter by brand; attributes on the product page; a cart line whose variant is gone is marked.
- Cancel order and delete account use `ConfirmDialog`; error toasts become a message in place.

## Capabilities

### New Capabilities

- `buyer-forms`: the forms of the buyer and the pictures they carry.

### Modified Capabilities

- `dispute-cases-ui`: a dispute is sent with a reason code, a note and evidence.

## Impact

`apps/buyer`, `packages/web/contract` (dispute view). No service and no proto change.

## Non-goals

- Pictures on the staff screens (`admin-decisions`).
- The words of refusals (`refusal-words`).

## Non-functional requirements

- A picture goes from the browser to the store, not through the app server; at most 5 pictures of 5 MiB.
- A signed address is written to no log.
- No new dependency.

## Data classification

Pictures of a dispute are confidential personal data, pictures of a review are public. The app keeps neither; it holds the key until the form is sent. Evidence links live 5 minutes.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Upload address | Information disclosure in logs | The app logs neither the address nor the store answer |
| Upload address | Tampering with another type or size | The address signs type and length; engagement checks the stored object |
| Dispute evidence | Information disclosure through a cache or referrer | A plain picture element, no image optimiser; the link opens with `noreferrer` and expires after 5 minutes |
| Policy of the app | Elevation by a wider policy | The policy is unchanged: only the origin of the store that it already named |
| Store | Cross-origin requests of another site | The store answers every origin; a write or a private read still needs a signed address |
