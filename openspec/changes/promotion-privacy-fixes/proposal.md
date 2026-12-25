## Why

The privacy review of `promotion` (P1-41, `design.md`) found that a failed look-up writes personal data to the log. The error of `GetActiveSubscriptionBySeller` holds the raw seller id and that of `GetByCode` the voucher code, which can be a personal one. The RPC layer logs the text of such an error, also when a client only cancels its request.

It also found that the shop vouchers and flash sales of an erased seller stay active. A buyer who saved such a voucher still sees it, with the raw seller id, for a shop that is gone. The owner decided on 2026-12-25 to end them, which changes PRO-2.

## What Changes

- The erasure of a seller deactivates the shop vouchers and cancels the flash sales that have not ended.
- Both errors no longer hold the value that was looked up.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `promotion-user-erasure`

## Impact

`promotion`: two statements in the erasure and two error texts. No migration, contract or setting.

## Non-goals

- The seller id in the ended rows: question DL-5. A call that knows the code of an ended voucher still gets it.
- Holds taken before the erasure: they are committed or released as before.
- Sellers erased before this change.
- The questions for the DPO in `design.md`.
- Log lines written before this change.

## Non-functional requirements

- The request id in the log line still leads to the call.

## Data classification

A seller id and the code of a personal voucher are personal data. They leave the log; nothing new is stored.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Sellers and buyers | Information disclosure: the log names a user, and an erasure does not reach the log | The error text holds no id and no code |
| Operators | Repudiation: a failure cannot be traced | The request id stays in the log |
