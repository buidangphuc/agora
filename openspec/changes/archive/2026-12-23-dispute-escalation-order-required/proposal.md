## Why

The scenario "Order unavailable fails closed" of `dispute-escalation` names an engagement service that runs without
`UPSTREAM_ORDER_ADDR`. That mode is gone: `engagement-sdk-runtime` refuses an empty address at startup in every `ENV`. The scenario
also names a timeout that no test covered.

## What Changes

- The scenario names two outages: `order` is down, and `order` does not answer in time.
- A test covers the timeout. No product code changes.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `dispute-escalation`: the outage scenario drops the unset address.

## Impact

- `contexts/community/engagement` tests and `FEATURES.yaml`.

## Non-goals

The startup check of `UPSTREAM_ORDER_ADDR`, which `engagement-sdk-runtime` already specifies.

## Non-functional requirements

- Latency: a read of the return that gets no answer ends within the 2 s call timeout.

## Data classification

No data is collected or stored.

## Threat model

- Fail open: an outage of `order` could let a dispute be stored for a return that was never checked. The call fails closed, and a test
  covers both outages.
