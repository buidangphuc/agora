## Why

Staff decisions that move money, close a case or block a person are confirmed in different ways or not at all, and some send no reason code, so the services refuse them. A refund is confirmed without the shipping part and the platform voucher that the seller is shown.

initiative: ui-system (round R3, ADMIN-DECISIONS)

## What Changes

- Force cancel, approving, refunding and rejecting a return, booking an undo again, closing a cash claim or a dispute hold, a goodwill refund, a provider refund sent again or paid by hand, every payout step, a referral reward and a dispute ruling or refusal ask in the shared confirm dialog, which keeps a refused action open.
- Approving, refunding now and a goodwill refund show the shared refund quote.
- Closing a cash claim or a hold, a goodwill refund and a refund paid by hand send a reason code of their list; the note is required only for "Khác".
- A ledger adjustment keeps its own two-step confirmation with its resend of an unanswered booking.
- Blocking and visibility decisions (account status, shop suspension, review hide and show, identity check, listing moderation, AI answer reject, cash flag, handing an order over) ask in the same dialog with their reason codes. A failed form keeps its input.
- Moderation shows pictures, description and a link; identity documents are shown on the page and approval waits until they were opened; dispute evidence is shown as pictures.
- The order saga view reads `detail_code`, the voucher form allows only the letters and digits that `promotion` accepts, the evaluation form reads the wrong field from the metadata, the customer page retries a failed section, and the moderation queue keeps the answer cursor.

## Capabilities

### New Capabilities

- `admin-decisions`: how a member of staff confirms a decision in the admin app.

### Modified Capabilities

- `dispute-cases-ui`: a ruling and a refusal are confirmed in a modal dialog.
- `admin-moderation-ui`: approval asks first, reason codes on review and AI answer decisions.
- `admin-kyc-queue-ui`: documents on the page, approval after all were opened.
- `admin-user-enforcement-ui`: a status change asks first.
- `shop-status-screens`: a suspension takes a reason code.

## Impact

`apps/admin`, plus a `frames` option of `packages/web/config` (the object store and `blob:`) and the build setting `NEXT_PUBLIC_MEDIA_BASE_URL` of the admin app in its `Dockerfile`, the local tooling and the environments. `verification` signs document links with `response-cache-control=no-store`. No contract.

## Non-goals

- The words of a refusal (package WORDS-CHECK).
- Seller and buyer screens.
- Changes of the ledger adjustment desk.

## Non-functional requirements

- Every dialog control is at least 44 px high.
- One confirmation sends one call; a second click while it runs sends nothing.
- A refused or unanswered call keeps the dialog and what was typed.
- No new dependency.

## Data classification

No new data. Reason codes and notes are stored by the services as before.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money decisions | Tampering: a server action called with a code outside its list or without the note of "Khác" | Each action checks the code against the enum and the note against the field limit before the call; the service checks again |
| Money decisions | Elevation of privilege | The permission check of each action is unchanged and runs first |
| Decisions | Repudiation | The services keep the actor, the code and the audit record as before |
| Quote shown | Information disclosure | The quote is the one staff with the permission of the decision could already read |
| Identity documents and evidence | Information disclosure: a signed link kept or framed | Links of 5 minutes, only after the audited call, not logged, signed as not to be stored; the page reads the file without the browser cache and removes it when the link expires; `frame-src` and `img-src` allow the object store origin only |
| Notes | Information disclosure: personal data typed into a note | Length limits as before; no note is logged by the app |

## Rollout and rollback

Released with the admin app. A fault is fixed forward.
