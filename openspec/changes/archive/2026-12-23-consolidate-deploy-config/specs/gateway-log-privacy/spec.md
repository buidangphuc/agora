## MODIFIED Requirements

### Requirement: Deployment declares the secret
The secret SHALL be declared where the gateway env is declared, mirroring team-identity and team-domain.

#### Scenario: GW-FP-12a compose and example env declare the key
- **WHEN** a lint reads `docker-compose.services.yaml` (service team-gateway) and `team-gateway/.env.example`
- **THEN** each SHALL set `LOG_KEY_FP_SECRET` to a non-empty local-only value
- **VERIFIED BY**: `scripts/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12a_compose_declares_key_with_non_empty_local_value`

#### Scenario: GW-FP-12b README documents the key
- **WHEN** a lint reads the `team-gateway/README.md` env table
- **THEN** it SHALL contain a `LOG_KEY_FP_SECRET` row
- **VERIFIED BY**: `scripts/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12b_readme_env_table_has_key_row`

#### Scenario: GW-FP-12c gitops injects the key from Vault with no literal
- **WHEN** a lint reads `platform-gitops/platform/vault-config/vault-config.yaml` and `platform-gitops/services/team-gateway.yaml`
- **THEN** the gateway SHALL have `secrets.enabled: true` with its Vault bag seeded with `LOG_KEY_FP_SECRET`, and neither file SHALL hold a literal secret value for the gateway
- **VERIFIED BY**: `scripts/asdlc/tests/test_gateway_log_key_fp_secret_declared.py` `test_GW_FP_12c_vault_seeds_key_into_gateway_bag`
