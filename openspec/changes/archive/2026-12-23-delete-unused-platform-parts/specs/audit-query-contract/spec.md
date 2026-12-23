## MODIFIED Requirements

### Requirement: Producers receive the audit address in compose

The root `docker-compose.services.yaml` SHALL set `UPSTREAM_AUDIT_ADDR=team-audit-svc:50066` in the environment of team-verification, team-domain, team-order, team-payment and team-promotion, and SHALL keep the existing value on team-engagement. No other service SHALL gain the variable.

#### Scenario: Six producers have the audit address
- **WHEN** `docker compose config --format json` is rendered and each service environment is read
- **THEN** `team-verification`, `team-domain`, `team-order`, `team-payment`, `team-promotion` and `team-engagement` each have `UPSTREAM_AUDIT_ADDR` equal to `team-audit-svc:50066`, and exactly those six services have it
- **VERIFIED BY**: rendered-config assertion script run in tasks 3.1 (reads only the root `docker-compose.services.yaml`)

#### Scenario: Compose file stays valid
- **WHEN** `docker compose config -q` runs
- **THEN** it exits 0
- **VERIFIED BY**: `docker compose config -q` (tasks 3.1)

#### Scenario: Wrong or missing address is detected
- **WHEN** any of the six producers has `UPSTREAM_AUDIT_ADDR` missing or not equal to `team-audit-svc:50066`, or a service outside the six has it
- **THEN** the rendered-config assertion exits non-zero and the contract slice is not done
- **VERIFIED BY**: rendered-config assertion script run in tasks 3.1
