## Why

Staff lists and queues of the admin app page forward only, mark the chosen filter for screen readers alone, draw states as plain words, and show a failed read as grey text without a retry. Several lists have no loading state, and hand-made tables push the page sideways or cut their last column.

initiative: ui-system (round R3, ADMIN-LISTS)

## What Changes

- Every list and queue pages with the shared cursor pager: first, previous, next and the page number, with the way back in the URL.
- A status filter is the shared filter bar, which shows the chosen value.
- A state is a status tag with one tone per meaning.
- A failed read is the shared error state with a retry.
- Every list has a loading state.
- Hand-made tables become the shared table.
- The overview description says goods value. A parcel of the shipping app keeps the place it was opened from.
- The shared pager takes a key prefix for a second list of one page.

## Capabilities

### New Capabilities

- `admin-lists`: how a list of the admin app pages, filters, shows a state, fails and loads.

### Modified Capabilities

- `shipping-app`: a parcel keeps the place it was opened from.
- `admin-moderation-ui`: unread assistant replies are said, with a retry, and do not make an empty queue.

## Impact

`apps/admin`, `apps/shipping`, and the pager and filter bar of `packages/web/ui`. No service, no contract.

## Non-goals

- Confirmations, dialogs and decision forms (ADMIN-DECISIONS).
- Turning the dispute cards into a table: each card holds its decision form.

## Non-functional requirements

- Every filter and pager control is at least 44 px high.
- The chosen filter and the current page are carried by ARIA states.
- The way back holds at most 10 cursors in the URL.
- No new dependency.

## Data classification

No new data. The URL of a list holds its filters and opaque cursors, as before.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| List reads | Tampering: a crafted cursor or page number in the URL | The parsers cap the cursor as before and the service refuses an unknown one; the earlier cursors and the page number only build links of the same path |
| List pages | Information disclosure: the account search text is repeated in the pager links | It was already repeated in the next link; the pages keep `referrer: no-referrer` |
| List pages | Elevation of privilege | No new read and no new action; the permission checks of the pages are unchanged |

## Rollout and rollback

Released with the admin app. A fault is fixed forward.
