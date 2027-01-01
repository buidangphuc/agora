## Decisions

- The reason of a cancel comes from the parcel state, never from `ParcelMoved.reason`, which is free on a cancel.
- Buyer and seller ids are never compared: they are hashes after an erasure.
- A lost compare-and-set is read and decided again, at most 3 times, so that a rule that differs between the table and the store cannot block the topic.
- Database errors of class 22, 23 and 54 and an undo that cannot be calculated are permanent; everything else is an outage.
- Hanging orders are a reconciliation rule, not a gauge of their own.

## Clarifications

- Owner, 2027-01-01: the way out for staff is in `docs/runbooks/alerts.md`.
