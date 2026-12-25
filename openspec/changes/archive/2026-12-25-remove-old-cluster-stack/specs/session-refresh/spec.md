## ADDED Requirements

### Requirement: The refresh token key is a required secret with a guard

`identity` SHALL read `REFRESH_TOKEN_HMAC_SECRET` and SHALL refuse to load in every ENV when it is empty, blank or shorter than 32 characters, with an error naming the variable. In a strict ENV it SHALL refuse the development value committed in `.env.example` and the compose file, with an error containing `refusing to start` and no secret text. The secrets script of `dev` SHALL generate the value for `identity` only and keep an existing one, and no manifest SHALL hold a literal value.

#### Scenario: The refresh token key is required in every ENV
- **WHEN** settings load with `ENV=local` and `ENV=production` and the key is empty, blank, 31 characters or 32 characters long
- **THEN** the first three are refused with an error naming `REFRESH_TOKEN_HMAC_SECRET` and the last one loads
- **VERIFIED BY**: `identity` `internal/config` `TestRefreshTokenSecretRequiredInEveryEnv`

#### Scenario: The committed refresh token key is refused in a strict ENV
- **WHEN** settings load with the committed development value in `staging`, `production` and `local`
- **THEN** the first two are refused with `refusing to start` and without the secret in the text, and `local` loads
- **VERIFIED BY**: `identity` `internal/config` `TestStrictEnvRefusesDevRefreshTokenSecret`

#### Scenario: The secrets script generates the refresh token key once

- **WHEN** `infra/cluster/dev-secrets.sh` runs on a cluster without Secrets, and again when they exist
- **THEN** the first run writes a random `REFRESH_TOKEN_HMAC_SECRET` for `identity` and for no other service, and the second run changes nothing
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_generated_once`

## REMOVED Requirements

### Requirement: The refresh token key is a guarded required secret

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `The refresh token key is a required secret with a guard`.
