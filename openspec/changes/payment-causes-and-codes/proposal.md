## Why

A payout account is typed again for each payout and checked only by the web app, a bank reference of a refund by hand can be used twice, its cause is free text, limit refusals carry no numbers and code columns take any text.

initiative: ui-system

## What Changes

- The payout account has one form in the service and the table; the last used one is offered masked and can be named by a new payout.
- A bank reference has one spelling, A-Z and 0-9, and is unique.
- A payout with an empty account cannot be approved; the migration empties the account of an unknown bank.
- A refund paid by hand needs a cause code; the note is required only for OTHER.
- Limit refusals carry their numbers; the account and reference refusals have reasons.
- The code columns of `payment` get CHECK constraints (migration `0015_causes_and_codes`).

## Capabilities

### New Capabilities

- `payment-causes-and-codes`: the rules above.

### Modified Capabilities

None.

## Impact

`contexts/payment`, `contracts` (additive fields of `payment.proto`, `refusal-reasons.json`, `payment-limits.json`). The admin app sends no cause yet: recording a payment by hand is refused until the screen of wave R3 of the UI plan, in the same pull request.

## Non-goals

- The screens of seller and admin.
- The refund quote for staff: `order` already sends the shipping part and the platform voucher part to staff.
- Erasing the note of a refund paid by hand (package ERASE).

## Non-functional requirements

- The wallet read of a seller makes one more read of the seller's payouts.
- The migration cleans older rows before it adds the constraints.

## Data classification

Confidential: bank account number and holder name. No new copy; the number is offered only masked and only to its owner.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Bank account of a seller | Information disclosure: another user or staff reads it through the offer | Offered only when the caller is the seller, the number masked |
| Payout destination | Tampering: a payout names the account of another seller | The named payout must belong to the caller, else NotFound |
| Money of a refund | Repudiation: one bank transfer recorded for two refunds | Unique index on the normalised reference |

## Rollout and rollback

Released with the UI system. The down migration drops the constraints and the cause column; cleaned values stay.
