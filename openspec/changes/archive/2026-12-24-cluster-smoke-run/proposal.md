## Why

`make -C infra/cluster smoke` failed 3 of 5 scenarios on the kind cluster (2026-12-23). The buyer journey logged in as the
seeded admin, which a cluster does not have. The home recommendations and the seller forecast read the compose stores on
localhost. Behind these, two more faults would have stopped the same scenarios: `analytics` has no `FORECAST_REDIS_URL` in the
cluster, so it never serves the forecasts the nightly job writes, and the buyer image sends its tracking to
`localhost:8080`, where the cluster has no gateway. Over plain `http` a cluster page is also no secure context: the checkout cannot
make its idempotency key, and a browser drops the `Secure` cookies of `staging`.

## What Changes

- The buyer journey needs no admin: the seller of the listing offers the voucher, through the public API.
- The buyer journey proves the purchase with the page's own beacon and the seller funnel, not with the warehouse file.
- `smoke` and `smoke-staging` run one script. It accepts only the kind cluster of this machine, forwards `qdrant`, `valkey` and
  the gateway for the length of the run, and closes them. It opens the buyer app over `https`
  and pauses between browser actions: at full speed one buyer passes the default rate limit of the gateway (20 calls/s, burst 40).
- `analytics` reads the forecast store in the cluster.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `local-cluster-image-wiring`: how the smoke run reaches the cluster.
- `analytics-demand-forecast`: the cluster reads the store the job writes.

## Impact

`infra/cluster`, `infra/gitops/platform/analytics`, `e2e`. No service code, proto or migration. Rollback is a revert.

## Non-goals

Seeding an admin in a cluster: `admin-bootstrap` stays as it is. A buyer image built for the cluster address.

## Non-functional requirements

- The forwards open in seconds and add no load to the cluster.

## Data classification

No new data. The forecast key a scenario writes holds generated ids and expires after 15 minutes.

## Threat model

The forwards listen on loopback only and end with the run. The script names the kube context in every call and refuses one
whose API server is not on this machine, so it cannot reach a shared cluster.
