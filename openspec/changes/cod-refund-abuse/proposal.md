## Why

A seller can close a cash-on-delivery return as refunded outside the system. Nobody checks the claim: the buyer hears nothing and cannot dispute it, and a seller
who does this with every order is seen by nobody.

## What Changes

- The buyer is told when a seller says that a return was refunded outside, and has 7 days to say "Chưa nhận được tiền", which opens a dispute.
- The buyer can also dispute an approved cash return that the seller leaves open for 3 days, and a rejection for 7 days even when the return window is closed.
- A seller with at least 5 such refunds and more than 20 % of the delivered cash orders in 30 days gets one flag in a new admin tab. An admin decides; nothing is automatic.
- A cash return settled in the last 7 days keeps the seller from deleting the account.

## Capabilities

### New Capabilities
- `seller-cod-flags`: the count, the flag, its two admin RPCs and the tab.

### Modified Capabilities
- `order-receipt-completion`: when a return can be disputed.
- `return-refund-settlement`: the fact `ReturnSettledOutside`.
- `notification-order-work`: the message to the buyer.
- `dispute-cases-ui`: the button, the note on cash and the confirm text.
- `order-user-obligations`, `order-user-erasure`: the 7 days of the seller and the flags.
- `edge-route-policy`, `audit-query-contract`: two admin RPCs and one audit action.

## Impact

- `contracts/platform/{order,audit}/v1`, `contexts/ordering/order` (migration 0005), `contexts/messaging/notification`, `edge/gateway`, `apps/admin`, `apps/buyer`.
- Three optional settings of `order`, all with defaults.

## Decisions

- Both signals count, and no penalty is automatic (owner, 2026-12-23). The limits of 3 and 7 days were approved the same day.
- The threshold has no data behind it, so it is a setting.
- The flag lives in `order`, which owns both counts. Buyer reports stay for listings only.
- An approved return left open, or a late rejection, can be disputed too. Otherwise doing nothing would be safer than recording a refund.
- An open dispute or an open flag does not block the deletion of an account: nobody is left to penalise. A fresh settlement does, for 7 days.
- A ruling for the buyer on a settled return changes nothing in `order`: Agora holds no cash. The apps say so.
- The audit entry names the seller as the target and carries the flag id and the outcome, not the note, which may hold personal data.
- The flag list sends no buyer id and no reason of a return. The admin reaches both through the dispute.

## Non-goals

- Automatic penalties, a refund paid by Agora, and flags for rejected returns.

## Non-functional requirements

- Performance: the count runs only when a return is settled outside, over an index on seller and time.
- Concurrency: an advisory lock per seller, taken before the order row, serialises the count. A resolve takes the same lock.
- Security: both RPCs need `admin` and `order.admin`, at the edge and in the service.

## Data classification

A flag holds a seller id, two counts, times, the id of the admin and a free note of at most 500 characters: pseudonymous business data about a seller. It is shown to admins only and
is deleted when the seller is erased.

## Threat model

- Spoofing and elevation: a seller cannot read or close a flag; the edge and the service both check the scopes.
- Tampering: a seller can lower the share with own cash orders, so the buyer's report does not depend on the share.
- Repudiation: a resolve is audited before it is applied.
- Information disclosure: the event and the notification reach the buyer of the order only.
