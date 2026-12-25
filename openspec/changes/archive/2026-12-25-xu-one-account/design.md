## Decisions

- **Lots, no stored balance.** Without lots "the oldest first" has no answer, and a stored balance would be wrong between an expiry and
  the sweep.
- **Expiry.** `expires_at` is 23:59:59 in Vietnam on the same calendar day 12 months later, as vouchers end; 29 February becomes
  28 February. A lot is live while `expires_at > now`, so reads do not wait for the sweep.
- **Lock order.** Erasure lock of the user (`store.LockLiveUsers`), account row, lot. The erasure takes the first lock exclusively.
- **Erasure mark.** The mark that F6 asks for exists: `store.LockLiveUsers` since `erased-users-late-events`. It is used as it is.
- **Source of a check-in lot.** User id and Vietnam day. It disappears with the lot on erasure.
- **Check-in reply.** A second check-in of the day answers 0 earned with the present balance and streak, as before.

## Clarifications

None open. The amounts (200 xu, 12 months) are owner decisions of 2026-12-24.
