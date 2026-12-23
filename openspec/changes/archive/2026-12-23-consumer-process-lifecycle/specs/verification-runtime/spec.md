## MODIFIED Requirements

### Requirement: Health reflects the database and liveness does not

`verification` SHALL register a `postgres` health checker so the overall (readiness) status is SERVING only while the database answers, and SHALL keep the `liveness` health service SERVING while the database is down. A broker that stops at any moment SHALL NOT end the service or change either status. On shutdown `Run` SHALL drain health before it stops the gRPC server and SHALL return nil within `SHUTDOWN_GRACE` when its context ends.

#### Scenario: Healthy database serves
- **WHEN** `Run` is up with a reachable database
- **THEN** the overall status and the `liveness` service are both SERVING within one health interval
- **VERIFIED BY**: `verification` `internal/app` `TestHealthServingWhenDatabaseUp`

#### Scenario: Readiness fails when the database is lost, liveness stays
- **WHEN** the database stops answering while `Run` is up
- **THEN** within one health interval the overall status is NOT_SERVING and the `liveness` service is still SERVING
- **VERIFIED BY**: `verification` `internal/app` `TestReadinessFollowsDatabaseLivenessIndependent`

#### Scenario: Context cancel shuts down within the grace
- **WHEN** the context passed to `Run` is cancelled with `SHUTDOWN_GRACE=2s`
- **THEN** `Run` returns nil within 2 s and the listener is closed
- **VERIFIED BY**: `verification` `internal/app` `TestRunShutsDownWithinGrace`

#### Scenario: verification outlives a broker that stops before the commit
- **WHEN** a consumer of the running service has applied an event and the broker stops before the offset is committed, for 15 s
- **THEN** `app.Run` does not return, `""` and `liveness` stay SERVING, and after the broker is back the next event is applied
- **VERIFIED BY**: `contexts/identity/verification/internal/app` `TestServiceOutlivesABrokerThatStopsBeforeTheCommit`
