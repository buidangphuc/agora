## MODIFIED Requirements

### Requirement: Deployed envs enable it, local does not

The gitops values for staging and prod SHALL set `COOKIE_SECURE` to `true`, and local compose and local values SHALL NOT define it.

#### Scenario: Cookie secure: staging and prod set it
- **WHEN** the gitops values for `team-frontend` are rendered for staging and for prod
- **THEN** the container env SHALL contain `COOKIE_SECURE: "true"` in both, and a missing key SHALL fail the manifest test
- **VERIFIED BY**: `platform-gitops/tests/test_frontend_cookie_secure_manifests.py` (manifest test)

#### Scenario: Cookie secure: local compose leaves it unset (boundary)
- **WHEN** `docker-compose.services.yaml` and `platform-gitops/envs/local/values.yaml` are read
- **THEN** neither SHALL define `COOKIE_SECURE`, and `team-frontend/.env.example` SHALL document it commented out or set to `false`
- **VERIFIED BY**: `platform-gitops/tests/test_frontend_cookie_secure_manifests.py` (manifest test)
