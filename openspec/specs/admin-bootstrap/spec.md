# admin-bootstrap Specification

## Purpose
Defines how the first admin account is created in `identity`.

## Requirements

### Requirement: The admin account is seeded only when explicitly enabled with a supplied password

`identity` SHALL NOT create any account with a built-in password. It SHALL seed an
admin only when `SEED_ADMIN_ENABLED=true`, using `SEED_ADMIN_EMAIL` (default
`admin@agora.test`), stored as a confirmed address, and `SEED_ADMIN_PASSWORD`, which has no default. If seeding is enabled and the password is
empty or shorter than 12 characters, the service SHALL fail to start with a clear error.
Seeding is off by default; the local compose stack enables it with a dev-only password
from its env. A deployment manifest SHALL NOT hold a value of the seed; an environment of the
local cluster names the keys, and their values are generated in its Secret.

#### Scenario: Default configuration creates no admin

- **WHEN** `identity` starts with no `SEED_ADMIN_*` variables against an empty database
- **THEN** no admin user exists and a login as `admin` / `admin123` fails
- **VERIFIED BY**: `contexts/identity/identity/internal/app/run_test.go` `TestRunSeedsNoAdminByDefault`, `contexts/identity/identity/internal/config/config_test.go` `TestSeedAdminDefaultsOff`

#### Scenario: Enabled seeding without a password refuses to start

- **WHEN** `identity` starts with `SEED_ADMIN_ENABLED=true` and no `SEED_ADMIN_PASSWORD`
- **THEN** the process exits non-zero with an error naming `SEED_ADMIN_PASSWORD`
- **VERIFIED BY**: `contexts/identity/identity/internal/config/config_test.go` `TestSeedAdminLoadFailsFast`

#### Scenario: Local stack seeds the dev admin from env

- **WHEN** the local compose stack starts with `SEED_ADMIN_ENABLED=true` and a dev password
  set in its env
- **THEN** the e2e admin login with those credentials succeeds

#### Scenario: Deployment manifests never enable seeding

- **WHEN** the gitops manifests for `identity` are rendered
- **THEN** they contain no `SEED_ADMIN_ENABLED=true` and no admin password literal
- **VERIFIED BY**: `infra/gitops/tests/test_identity_seed.py` `test_no_manifest_or_render_enables_the_admin_seed`
