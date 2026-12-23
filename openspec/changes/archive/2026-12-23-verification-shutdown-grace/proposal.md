## Why

verification gives its gRPC server the whole `SHUTDOWN_GRACE` to finish running calls, but gives the lifecycle runner the same
total. The runner keeps a part of it for the closers, so with the default of 10 s it cuts the server off after 8 s: `Run` returns
an error and the closers, the Postgres pool included, start while a call is still served.

## What Changes

- verification adds the time of its workers and closers (2 s each) to `SHUTDOWN_GRACE`, as referral does since
  consumer-process-lifecycle.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `verification-runtime`: a running call keeps the whole grace.

## Impact

- `contexts/identity/verification/internal/app`, its README and FEATURES.yaml. No setting is added or renamed.

## Non-functional requirements

- Shutdown: at most `SHUTDOWN_DRAIN_DELAY` + `SHUTDOWN_GRACE` + 4 s. With the default grace this stays under the 30 s that Kubernetes
  waits by default. An idle service stops as fast as before.

## Data classification

No data is collected, stored or logged by this change.

## Threat model

- Denial of service: the stop stays bounded, a call that hangs is cut off at `SHUTDOWN_GRACE`.
- Data integrity: the database pool no longer closes under a running KYC call.
