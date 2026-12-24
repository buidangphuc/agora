## Why

New tests of existing features were red on the unchanged code:

- A flush of the browser event queue sends the whole buffer as one request. The gateway refuses more than 100 events with 400 and more than 64 KiB with 413, so one large list on top of a waiting buffer loses every event in it.
- When the live stock of a flash sale cannot be read, the buyer app answers 0 left. The product page then shows a running sale as sold out.
- The seller forms accept a price with a fraction, and the gateway layer cuts or rounds it: a listing typed as 29990.9 is sold for 29990. The forms use `noValidate`, so the browser does not stop it. An amount above 2^53 changes in the same way.

## What Changes

- The queue splits a flush into requests of at most 100 events and 64 KiB, in order. A normal flush stays one request.
- `getFlashSaleStock` of the buyer app lets a failure through, so the banner keeps the last known count.
- Listing, variant and combo prices, the ad budget and the bid must be whole dong that a JavaScript number holds exactly. The forms name the field, and the server actions refuse the same input before any call.

## Capabilities

### Modified Capabilities
- `tracking`, `ui-product-detail`, `ui-seller`

## Impact

`packages/web/analytics`, `apps/buyer`, `apps/seller`. No contract, data, event or configuration change.

## Non-goals

- The limits of the gateway stay as they are.
- The voucher and flash-sale forms of the seller marketing hub keep their rules.

## Non-functional requirements

- No new dependency and no extra request for a buffer within the limits.
- A failed stock poll is retried by the next poll after 5 s, as before.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The browser limits only keep events; the gateway still enforces its own caps on every request.
- A tampered amount changes nothing new: the services validate the amount and the owner, as before.
- Authorization rules are unchanged.
