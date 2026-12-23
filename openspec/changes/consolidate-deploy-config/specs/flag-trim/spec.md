## MODIFIED Requirements

### Requirement: Only four switches remain
Settings SHALL keep exactly these on/off and selector settings:
- `CHAT_BACKEND: Literal["mock","llm_router"]`
- `RAG_ENABLED: bool`
- `AI_USE_SCOPE_REQUIRED: bool`
- `DOCS_ENABLED: bool`

`DOCS_ENABLED` defaults to true only when `ENVIRONMENT` is local, dev or test.

Settings SHALL NOT have these fields:
- the removed flags: `GRPC_REFLECTION_ENABLED`, `GRPC_BEARER_FALLBACK_ENABLED`, `GRPC_RATE_LIMIT_ENABLED`, `GRACEFUL_SHUTDOWN_ENABLED`, `REQUEST_TIMEOUT_ENABLED`, `SECURITY_HEADERS_ENABLED`, `SECURITY_HSTS_ENABLED`, `GZIP_ENABLED`, `RATE_LIMIT_ENABLED`, `RATE_LIMIT_IP_ENABLED`, `RATE_LIMIT_PRINCIPAL_ENABLED`, `QUOTA_ENABLED`, `TAXONOMY_PERSISTENCE_ENABLED`, `LISTING_INDEXER_ENABLED`, `OTEL_ENABLED`, `LANGFUSE_ENABLED`;
- the removed backend selectors: `RATE_LIMIT_BACKEND`, `QUOTA_BACKEND`, `RAG_BACKEND`, `RAG_EMBED_BACKEND`, `RECS_BACKEND`.

#### Scenario: removed keys in an env file
- **WHEN** a `.env` file passed to Settings contains any removed key
- **THEN** Settings validation fails
- **VERIFIED BY**: `team-ai/tests/unit/core/test_team_ai_runtime.py` `test_removed_flags_are_rejected_in_env_files`

#### Scenario: gitops environment still validates
- **WHEN** Settings are built from the values in `platform-gitops/services/team-ai.yaml` as OS environment variables, plus `AUTH_API_KEYS`
- **THEN** validation passes
- **VERIFIED BY**: `team-ai/tests/unit/core/test_team_ai_runtime.py` `test_gitops_environment_validates`

#### Scenario: docs default
- **WHEN** `ENVIRONMENT=production` and `DOCS_ENABLED` is unset
- **THEN** the OpenAPI docs routes are not served
- **AND** with `ENVIRONMENT=local` they are served
- **VERIFIED BY**: `team-ai/tests/unit/core/test_flag_trim.py` `test_docs_are_off_in_production_by_default`, `test_docs_are_on_locally_by_default`
