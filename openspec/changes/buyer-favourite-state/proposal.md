## Why

Every heart on a card starts empty, also for a listing that the buyer saved. The click tells success before the server answers, and a guest is told that the listing was saved and then that it failed.
This is package W0-B of `plans/ui-system/plan.md`.

initiative: ui-system

## What Changes

- One provider in the shop layout reads the saved ids of a signed-in buyer once after the page is shown, up to 500. A guest causes no call.
- All hearts of one listing on a page change together. The product page starts from its server value.
- The success message comes after the answer; a failed call puts the heart back.
- A guest who clicks a heart goes to the login and comes back, without a message.
- `/favorites` shows full hearts for the saved listings. A collection view shows what the read says, because a collection may hold a listing that is not saved.
- The button is 44 px to touch and carries `aria-pressed`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `ui-discovery`: the product tile, and a new requirement for the hearts.

## Impact

Only `apps/buyer/**` and one e2e feature. No service, no proto, no new call of the gateway.

## Non-goals

- A read of the saved state for only the listings of a page.
- Hearts for more than 500 saved listings.

## Non-functional requirements

- At most five `ListFavorites` calls of 100 ids each after a page load of a signed-in buyer, none per card and none for a guest.
- The page renders without waiting for the read, and a failed read changes nothing but the hearts.
- The touch area of a heart is at least 44 px.
- Accepted cost, by code reading and not measured: the read is a server action and Next runs server actions one after another, so another action of the page waits until the read ends, and a navigation during the read renders the new page on the server a second time.

## Data classification

personal data: the buyer's own saved listing ids, sent to his own browser. Nothing of them enters an address, a log or a toast.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Saved listing ids | Information disclosure: the ids of one account shown to the next one in the same tab | The client state belongs to one user id and is empty for any other |
| Saved listing ids | Information disclosure or spoofing: a caller reads another account | `ListFavorites` takes the user from the token; the server action takes no argument |
| engagement | Denial of service: a large list walked again and again | Pages of 100, a stop at 500, one walk per page load |
