## Why

To follow one request, somebody has to read the log of each container. Every service writes the request id, but there is no place to search for it.

## What Changes

- The observability profile gains a log store (Loki) and a collector (Alloy), and Grafana gains the data source `Loki`.
- The text log of `ai` names the id `request_id`, as the others do.
- The runbook of a service says how to find one request or one order in the logs.

## Capabilities

### Modified Capabilities
- `observability`

## Impact

`infra/compose/infra.yaml`, `infra/observability`, the text log format of `ai`, `docs/runbooks/service.md`. No service depends on the store.

## Non-goals

- No log store for a real environment. That choice, with a retention period the DPO accepts, belongs to the environment.
- No alerts on logs.

## Non-functional requirements

- Off by default; a plain start runs no new container.
- About 150 MB of memory for the store and 100 MB for the collector when the profile is on.

## Data classification

The store holds what the services already write: ids of requests, orders and listings, and keyed fingerprints of users. Raw user ids and contact data are
not logged (`gateway-log-privacy`, `domain-consumer-logging`). Lines are deleted after 24 hours.

## Threat model

- The store has no login, so it publishes no port; Grafana, which has one, is the only way in.
- The collector reads the Docker socket. It runs without root, in the local profile only.
