## ADDED Requirements

### Requirement: The cockpit has a row for every service the gateway serves

`GET /api/admin/metrics` SHALL return one row per unit behind the gateway, and every RPC service the gateway serves SHALL
count in exactly one row, so that `total_rps` covers all forwarded traffic. The name and port of a row SHALL be those of
the unit in `units.yaml`.

#### Scenario: No served service is missing from the cockpit
- **WHEN** the RPC services the gateway serves are compared with the cockpit rows and with `units.yaml`
- **THEN** every served service is in exactly one row, no row names a service that is not served, and each row has the name and port of its unit
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_roster_test.go` `TestCockpitRosterCoversEveryServedService`
