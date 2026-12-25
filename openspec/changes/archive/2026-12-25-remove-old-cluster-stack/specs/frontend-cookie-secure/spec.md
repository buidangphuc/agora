## ADDED Requirements

### Requirement: Local environments leave it unset

Local compose and the previews, which are served over plain http, SHALL NOT define `COOKIE_SECURE`.

#### Scenario: Cookie secure: local compose leaves it unset (boundary)
- **WHEN** `infra/compose/services.yaml`, `e2e/compose/standing.yaml` and the preview render of each frontend are read
- **THEN** none SHALL define `COOKIE_SECURE`, the check fails for one that does, and `apps/buyer/.env.example` SHALL document it commented out or set to `false`
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` (manifest test)

## REMOVED Requirements

### Requirement: Staging enables it, local does not

**Reason**: The old staging is deleted, and no web app is deployed to another environment.

**Migration**: An environment that serves a web app over https sets `COOKIE_SECURE` in its own settings.
