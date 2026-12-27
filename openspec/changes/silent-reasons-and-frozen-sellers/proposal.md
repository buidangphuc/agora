## Why

Four defects on `main` (package F and M1 of `plans/core-entities`):

- A seller whose listing is rejected or banned reads "Lý do: ." with nothing behind it. `listing` sends the typed `reason`, `notification` still reads the deprecated text `reason_code`. For the same reason a hold because of the account (`SELLER_ENFORCEMENT`) is not recognised.
- `promotion` does not know that an account is suspended or banned. The renewal sweep charges the plan of a banned seller, and their ads keep a slot.
- The erasure of a user leaves their display name and the text of their messages in the chat notices of other people.
- The product page promises 7 days for a return. The system accepts returns for 15 days.

## What Changes

- `notification` reads the enum and has a Vietnamese label for every value.
- `promotion` keeps the account status of a user from `UserStatusChanged`, in its own consumer group, and asks it before a renewal charge and before it serves an ad.
- `notification` stores who caused a chat notice, neutralises these notices when that user is erased, and remembers a hash of the erased user for a chat event that comes late.
- The product page says 15 days.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `notification-service-runtime`
- `notification-user-erasure`
- `promotion-plan-billing`
- `promotion-ads-serving`
- `promotion-user-erasure`
- `ui-product-detail`

## Impact

`notification`: migration 0002, chat handler, eraser. `promotion`: migration 0002, one more consumer group on `identity.events` with its own dead-letter topic, renewal sweep, ad query. `apps/buyer`: one text. No contract change, no new setting.

## Non-goals

- No refund of a plan fee already charged to a banned seller.
- A click on an ad that was already shown before the ban is still counted.
- Payouts of a banned seller and the payout hold are package M2 and M3.

## Non-functional requirements

- One look-up by primary key more per due subscription, one anti-join by primary key per ad query.
- The status consumer starts at the beginning of `identity.events`, so a ban that is still in the topic before the first start is applied.
- An older event never replaces a newer one; a redelivery changes nothing.
- The version before the migrations runs on the new schemas.

## Data classification

`promotion_account_status` holds a user id and an account status (personal data). It is deleted when the user is erased, and an event after the erasure stores nothing. `notification_erased_users` holds the SHA-256 of a random user id, for 14 days, as `listing` does (question DL-5 to the DPO). `notifications.actor_id` is a user id; it is set to NULL when the actor is erased. No id is logged raw.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Wallet of a seller | Tampering: a ban arrives between the two halves of a renewal and the fee is charged | Both halves read the status under the lock of the seller; the status consumer takes the same lock |
| Erased user | Information disclosure: name and text stay with other people | The notices are overwritten in the erasure transaction |
| Erased user | Information disclosure: a late chat event stores them again | The handler looks for the hash under the lock that the erasure takes |
| Sellers | Denial of service: a lost status event blocks a shop | The status has its own group and dead letters; an expired suspension stops by its end time |
