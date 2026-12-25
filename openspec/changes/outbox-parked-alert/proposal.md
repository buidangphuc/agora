## Why

A parked outbox row blocks every later event of its aggregate and never resolves by itself. The relayer counts such rows in the gauge `outbox.rows`, but in compose only the gateway exports telemetry, so nobody sees the gauge. The compose Prometheus loads no alert rule at all.

## What Changes

- In compose, `identity`, `payment`, `listing`, `referral`, `order`, `engagement` and `chat` export telemetry to the collector when `OTEL_ENABLED=true`, as the gateway does. The default stays off.
- The alert rules live in `infra/observability/prometheus/rules/alerts.yml`, and the compose Prometheus loads them. The ConfigMap `prometheus-rules` of the cluster holds the same text, and a test compares the two.
- The new alert `OutboxRowsParked` fires when a service has a parked row for 5 minutes.
- `docs/runbooks/alerts.md` says how to find the cause and requeue the rows with `outbox-requeue`.

## Capabilities

### Modified Capabilities
- `observability`: outbox services export their backlog, compose loads the alert rules, and parked rows raise an alert.

## Impact

`infra/compose`, `infra/observability/prometheus`, `infra/gitops/platform/monitoring/alerts.yaml`, `infra/gitops/tests/local-only-keys.yaml` and the runbook. No service code changes.

## Decisions

- The series is `marketplace_outbox_rows{exported_job="<service>",state="parked"}`, read from a real scrape of the collector.
- The alert takes the maximum per service, so two replicas that count the same table raise one alert.
- `promotion` gets no settings, because package M7 deletes its outbox.
- The settings exist in compose only. The staging overlay that turned telemetry on for the gateway is deleted by the platform branches, and no other environment runs a collector.
- `OTEL_SERVICE_NAME` is not set: each service falls back to its own name.

## Non-goals

- Delivery to a person. It needs a shared environment and a real receiver.
- An Alertmanager in compose. A firing alert is visible in the Prometheus UI.

## Non-functional requirements

- Performance: with `OTEL_ENABLED=true` seven more services send traces and metrics, so the local collector and Jaeger use more memory. With the default nothing changes.
- Operability: the metric is exported every 10 seconds, as for the gateway.

## Data classification

No new data is collected or stored. The gauge holds row counts. The traces of the seven services go to the local Jaeger only.

## Threat model

- Information disclosure: the alert names a service and a count, no event and no person.
- Denial of service: the gauge reads the unpublished rows once per export interval, which is bounded by the backlog.
