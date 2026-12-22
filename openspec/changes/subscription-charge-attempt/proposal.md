## Why

The charge key `sub:<id>:<period_seq+1>:<plan_id>` protects a retry of the same plan only. When the reply to a booked
charge is lost and the seller then picks another plan, the second plan has another key and the seller pays twice for one
period. The renewal sweep has the same gap when the pending plan, `auto_renew` or the price changes between two tries.
A first-time seller was also charged twice on a plain retry, because the subscription id was rolled back with the charge.

Dropping the plan from the key is not a fix: team-payment refuses a known key with another amount, so a seller who has
already paid would lapse.

## What Changes

- The subscription row id is committed before the locked transaction, so it survives a rollback.
- Migration `0014_subscription_charge_attempt` adds `attempt_plan_id`, `attempt_period_seq` and `attempt_amount` to
  `seller_subscriptions`. The attempt is committed before each charge.
- `Subscribe` and the renewal sweep resolve an open attempt first: a booked one starts the paid term, a free one is
  replaced, an unknown one is refused or retried later.
- team-promotion learns the outcome from the existing `ChargeSellerFee` contract by sending an amount no wallet can hold.
  No proto, permission or team-payment code changes; the contract is written down and pinned by a test there.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `promotion-plan-billing`: a plan charge is recorded before it is sent and resolved before another one.
- `seller-fee-charge`: states what an unpayable amount returns for a booked and a free reference.

## Impact

- `team-promotion`: `internal/subscription`, `internal/consumer`, `internal/store`, `internal/upstream`, one additive
  migration. Rollback is a code revert; the columns can stay.
- `team-payment`: one test.
- `Subscribe` can now succeed with a plan other than the requested one, when that plan is already paid. The response
  carries the real plan.

## Non-goals

A background job that applies a paid plan before the seller or the renewal sweep acts; seller-facing text for a resumed
plan; a dedicated lookup RPC in team-payment.

## Non-functional requirements

- A paid subscribe takes two short transactions instead of one; the charge still runs under the seller's row lock and
  `UPSTREAM_PAYMENT_TIMEOUT` (default 2 s).
- The outcome lookup is one extra call, sent only when an earlier attempt differs from the wanted charge.
- The migration adds nullable columns only, so it does not rewrite the table.

## Data classification

`attempt_*` columns: pseudonymous business record on the seller's own row, purpose billing, basis contract performance,
removed when the charge is settled.

## Threat model

- Asset: the seller's wallet. The lookup cannot debit it: the amount is above any balance.
- Only the authenticated seller's own row is read or changed. No RPC, scope or route is added.

## Follow-ups

- team-frontend-seller: `subscribeAction` ignores the returned subscription and reports success for the requested plan.
  It should compare the returned `plan_id` with the requested one and name the plan that was activated.
