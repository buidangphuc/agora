## ADDED Requirements

### Requirement: Staging enables it, local does not

The staging values of team-frontend SHALL set `COOKIE_SECURE` to `true`, and local compose and local values SHALL NOT define it.

#### Scenario: Cookie secure: staging sets it
- **WHEN** `team-frontend` is rendered with the staging value files
- **THEN** the container env SHALL contain `COOKIE_SECURE: "true"` and every key of `services/team-frontend.yaml`, and a missing key SHALL fail the manifest test
- **VERIFIED BY**: `platform-gitops/tests/test_frontend_cookie_secure_manifests.py` `test_scenario_cookie_secure_staging_sets_it_and_keeps_the_base_env`

#### Scenario: Cookie secure: local compose leaves it unset (boundary)
- **WHEN** `docker-compose.services.yaml`, `platform-e2e/docker-compose.e2e.yaml` and the local render of each frontend are read
- **THEN** none SHALL define `COOKIE_SECURE`, and `team-frontend/.env.example` SHALL document it commented out or set to `false`
- **VERIFIED BY**: `platform-gitops/tests/test_frontend_cookie_secure_manifests.py` (manifest test)

## REMOVED Requirements

### Requirement: Deployed envs enable it, local does not

**Reason**: The prod overlay is deleted, and only the buyer app runs in staging.

**Migration**: See "Staging enables it, local does not".
