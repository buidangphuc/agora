## ADDED Requirements

### Requirement: The cockpit says in plain words what is missing

When the metrics source does not answer, the notice to staff SHALL say that the measuring system does not answer, without a product name. The name SHALL stay under the heading for engineers.

#### Scenario: The metrics source is down

- **WHEN** the cockpit answer has `prometheus_available: false`
- **THEN** the notice says "Hệ thống đo lường không trả lời" without a product name, and the engineer section names Prometheus
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `shows no numbers when every source is down (server-fetched payload)`
