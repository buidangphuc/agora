## ADDED Requirements

### Requirement: The deployment names the secret of the gateway
The secret SHALL be declared where the gateway env is declared, mirroring `identity` and `listing`.

#### Scenario: GW-FP-12a compose and example env declare the key
- **WHEN** a lint reads `infra/compose/services.yaml` (service `gateway`) and `edge/gateway/.env.example`
- **THEN** each SHALL set `LOG_KEY_FP_SECRET` to a non-empty local-only value
- **VERIFIED BY**: `tools/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12a_compose_declares_key_with_non_empty_local_value`

#### Scenario: GW-FP-12b README documents the key
- **WHEN** a lint reads the `edge/gateway/README.md` env table
- **THEN** it SHALL contain a `LOG_KEY_FP_SECRET` row
- **VERIFIED BY**: `tools/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12b_readme_env_table_has_key_row`

#### Scenario: GW-FP-12c gitops names the key with no literal

- **WHEN** a lint reads `infra/gitops/services/gateway.yaml`
- **THEN** the gateway SHALL have `secrets.enabled: true` and `LOG_KEY_FP_SECRET` in `secrets.keys`, and the file SHALL hold no value for it
- **VERIFIED BY**: `tools/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12c_gitops_names_the_key_of_the_gateway_secret`

## REMOVED Requirements

### Requirement: Deployment declares the secret

**Reason**: One of its scenarios described a part of the deleted `marketplace` stack.

**Migration**: The rest stays as `The deployment names the secret of the gateway`.
