## Why

- Several fixed sets travel as text in the contract, so each reader copies the words and a typo or a new value passes unnoticed.
- Notifications carry sentences that a service builds, so an app cannot write them in another way.
- Other work, the money flows among them, needs the enums before it can use them.

## What Changes

- New enums with typed fields: `ReturnReason`, `FlashSaleRefusal`, `AdPlacement`, `UserStatusReason`, `ConsentSource`, `KycDecision`, `TrackingHealth`, `TrackingIssue`, and `ListListingsRequest.status_filter` of `ListingStatus`.
- `Notification` gets `code` (`NotificationCode`) and `params` (`NotificationParams`). Numbers from 100 on of `NotificationCode` stay free for the money flows.
- Each replaced text field is deprecated. `OrderReturn.reason` and `CreateReturnRequestRequest.reason` stay as the note of the buyer.
- A contract test fails on a live text field whose name says that it holds a fixed set, unless it is listed with a reason.

## Capabilities

### Modified Capabilities
- `typed-app-values`

## Impact

`contracts` only. Additions and deprecations: no field is removed or renumbered. No service or app changes its behaviour, and no new field is filled or read yet.

## Non-goals

- Producers and readers of the new fields; later changes add them.
- `payment.proto`, which the money design owns.

## Non-functional requirements

- No runtime cost: nothing sends the new fields yet. The contract test reads descriptors only.

## Data classification

Nothing new is collected or stored: no service fills or reads the new fields yet. Of the values that `NotificationParams` will carry, `sender_name` is personal data and falls under the erase rules. The order id, the tracking code and the listing title are in the notification texts today.

## Threat model

- No new RPC, caller or permission. The new request fields are not read, so they change no decision.
- `NotificationParams` holds codes, ids, numbers and the names that the sentences hold today; it adds no personal data to a notification. A change that fills it keeps the rules of erasure for `sender_name`.
