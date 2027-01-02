## Why

A few state refusals still have no reason or an unexplained place in the contract test. The services send facts with their refusals, but the gateway drops most of them, and nothing says which facts a client may see. The limits that a form needs are typed again in the web, and two copies of `textcheck` can drift apart.

initiative: ui-system (wave R2, GLUE-REFUSALS)

## What Changes

- The last state and limit refusals have a reason or an allowed line with its cause; stale lines and an unreachable identity rule go.
- Each row of `refusal-reasons.json` names the metadata a client may see. A contract test compares it with the services, and the gateway list is tested against it. The gateway forwards metadata on `ALREADY_EXISTS` too.
- `contracts/testdata/field-limits.json` holds the limits a form needs, each service compares it with its constant, and `packages/web/contract` exports them. It takes in `payment-limits.json`.
- The two copies of `textcheck` become one package in `packages/go/pkg`.

## Capabilities

### Modified Capabilities

- `refusal-contract`

## Impact

`contracts`, `edge/gateway`, `contexts/identity/identity`; the services with a form limit or a copy of `textcheck`; `packages/web/contract`; `packages/go/pkg`.

## Non-goals

- Words and screens in the apps (WORDS and wave R3).

## Non-functional requirements

- No new call and no new query. The gateway looks a refusal up in a map.

## Data classification

No new personal data. Metadata holds limits, amounts of the caller, dates, field names and ids of the caller's own rows or of public listings.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Facts of a refusal | Information disclosure: an id of another person or a staff note reaches a client | The gateway forwards only the keys the table names; a new key turns the contract test red until the row names it, where review sees it |
| Amounts of a wallet or a campaign | Information disclosure to another user | They are sent only in the refusal of a call that the service has already scoped to the caller |
| A form limit | Tampering: the web allows more than the service | The service still checks; a test compares the file with the constant |

## Rollout and rollback

Released once with the apps of the same pull request. No production, no real data; a fault is fixed forward.
