# ADR-0024 — Promotion owns xu

**Status:** Accepted · **Date:** 2026-12-25 · **Relates to:** ADR-0002, ADR-0008, ADR-0020

## Context

A user had two numbers of xu. `engagement` counted check-in coins in `loyalty_accounts`; `referral` summed its released rewards and
published `ReferralRewardReleased`, which nobody read. Neither expired and neither could be spent. The owner wants one balance, an
expiry after 12 months, and later payment with xu at checkout.

## Decision

- `promotion` owns the xu account: tables `xu_accounts`, `xu_lots` and `xu_entries`, served by `XuService`.
- Every amount is a lot with its own `expires_at`: 23:59:59 in Vietnam on the same calendar day 12 months later, 28 February for
  29 February. The oldest lot is used first.
- The balance is the sum of the live lots. It is not stored. `xu_entries` is append-only, and the sum of the entries of a user equals
  the sum of the remaining xu of all lots.
- Each write takes the same locks in the same order: the erasure lock of the user, the account row, the hold, the lot.
- The daily check-in moves from `engagement` to `promotion`. `referral` keeps its reward ledger and its event; `promotion` consumes it.

## Alternatives considered

- **A new service.** Rejected: a database and a deployment for three tables, and no reason to split under ADR-0020.
- **`payment`.** Rejected: it holds real money. Xu must never become cash, so the two ledgers stay apart.
- **`engagement`.** Rejected: it is not part of the checkout saga, and it is already the least cohesive unit.
- **One number per user.** Rejected: "the oldest first" then has no answer.
- **A stored balance.** Rejected: a second truth, wrong between an expiry and the sweep.

## Consequences

- Check-in, reward and expiry are one transaction in one database. No new topic, no delay on the screen.
- A read sums the lots: at most 366 check-in lots per user and year.
- An expired lot counts as expired at once. The hourly sweep only writes the entry.
- `promotion` holds more. Xu are their own files in `internal/store` and `internal/rpc`, so they can move.
