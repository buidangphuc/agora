## MODIFIED Requirements

### Requirement: Health separates readiness from liveness

The gRPC health service SHALL report the overall status `""` from the registered check `postgres` only: Kafka is not a readiness check, and the service SHALL stay ready while the broker is down (the outbox retries and the consumer reconnects). A broker that stops at any moment SHALL NOT end the service. The service SHALL report the service `liveness` as SERVING for as long as the process runs, independent of those checks. On shutdown the overall status SHALL turn NOT_SERVING before the server stops.

#### Scenario: A database outage makes the service not ready but alive
- **WHEN** the Postgres check fails for one probe interval
- **THEN** the overall health status is NOT_SERVING and the `liveness` service is SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestDatabaseOutageIsNotReadyButAlive`

#### Scenario: A broker outage does not make the service not ready
- **WHEN** the Kafka broker is unreachable while Postgres is healthy
- **THEN** the overall health status stays SERVING and the `liveness` service is SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestBrokerOutageKeepsServiceReady`

#### Scenario: Recovery restores readiness
- **WHEN** the Postgres check passes again
- **THEN** the overall health status returns to SERVING within one probe interval
- **VERIFIED BY**: `payment` `internal/app` `TestReadinessRecoversAfterOutage`

#### Scenario: Shutdown drains health first
- **WHEN** the context passed to `app.Run` is cancelled
- **THEN** the overall status is NOT_SERVING before the gRPC listener closes, and `Run` returns nil within `SHUTDOWN_GRACE`
- **VERIFIED BY**: `payment` `internal/app` `TestShutdownDrainsHealthThenStops`

#### Scenario: payment outlives a broker that stops before the commit
- **WHEN** a consumer of the running service has applied an event and the broker stops before the offset is committed, for 15 s
- **THEN** `app.Run` does not return, `""` and `liveness` stay SERVING, and after the broker is back the next event is applied
- **VERIFIED BY**: `contexts/payment/payment/internal/app` `TestServiceOutlivesABrokerThatStopsBeforeTheCommit`
