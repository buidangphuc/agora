## Why

The privacy review of `promotion` (P1-41, `design.md`) found that a failed look-up writes personal data to the log. The error of `GetActiveSubscriptionBySeller` holds the raw seller id and that of `GetByCode` the voucher code, which can be a personal one. The RPC layer logs the text of such an error, also when a client only cancels its request.

## What Changes

- Both errors no longer hold the value that was looked up.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `promotion-user-erasure`

## Impact

`promotion`: two error texts. No migration, contract or setting.

## Non-goals

- The shop vouchers and flash sales of an erased seller (finding P2): the owner decides.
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
