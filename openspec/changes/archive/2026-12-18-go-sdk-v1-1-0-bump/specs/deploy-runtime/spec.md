## REMOVED Requirements

### Requirement: Services refuse unsafe configuration in staging and production
**Reason**: An unrecognised `ENV` now fails at load (go-sdk v1.1.0 `config.Runtime.Validate`), and the scenario "An unrecognised environment refuses reflection only" cannot be renamed in place.
**Migration**: The rules live in the same capability under requirement "Services refuse unsafe configuration in staging and production and an unrecognised ENV".

## ADDED Requirements

### Requirement: Services refuse unsafe configuration in staging and production and an unrecognised ENV

When `ENV` is `staging`, `stage`, `prod` or `production` (any case; a strict environment), every Go service SHALL refuse to start with `GRPC_REFLECTION_ENABLED=true` and SHALL report the offending setting by name. An `ENV` outside `local`, `test` and the strict set SHALL fail the load with an error naming `ENV`. Per service, in a strict environment:
- team-payment, team-verification, team-gateway and the team-analytics consumer and ga4-relay SHALL refuse a non-empty `MOCK_DATA` before any other validation; local and test environments SHALL accept it.
- team-identity SHALL refuse the committed development signing key (by public-key fingerprint, whatever the `JWT_KID`), `JWT_KID=dev-2026` and `PASSWORD_RESET_EXPOSE_TOKEN=true`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`, reporting every refusal of one start together.
- team-chat, team-notification, team-promotion, team-payment, team-engagement, team-domain and team-order SHALL refuse an empty `KAFKA_BROKERS`; team-chat, team-notification, team-payment, team-engagement, team-domain, team-order, team-search (indexer) and the team-analytics consumer and ga4-relay SHALL refuse an empty `LOG_KEY_FP_SECRET`. team-promotion has no `LOG_KEY_FP_SECRET` requirement.
- team-domain SHALL refuse `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY` equal to `minioadmin`.
- team-analytics SHALL refuse an empty `GA4_API_SECRET`, `GA4_MEASUREMENT_ID` or `GA4_EXPORT_DATASET`.

In every `ENV`, including `local`, every Go service that uses Postgres SHALL refuse an empty `DATABASE_URL` or an unreachable database (no durable-storage switch and no in-memory mode). Every Go service SHALL refuse an empty address for each upstream it calls, per this table (a service not listed for an address does not read it):

| Address | Required by |
|---|---|
| `UPSTREAM_AUDIT_ADDR` | team-verification, team-promotion, team-payment, team-engagement, team-domain, team-order, team-identity |
| `UPSTREAM_ORDER_ADDR` | team-payment, team-engagement |
| `UPSTREAM_DOMAIN_ADDR` | team-order, team-promotion, team-notification |
| `UPSTREAM_PROMOTION_ADDR` | team-order |
| `UPSTREAM_IDENTITY_ADDR` | team-order, team-notification |
| `UPSTREAM_AI_ADDR` | team-domain, team-search indexer |

The team-identity session store is team-identity's own Postgres tables, reached through `DATABASE_URL`; it is not a separate deploy setting and has no address key. `ENV` and `GRPC_PORT` SHALL have no default: an unset or empty value is refused in every `ENV`. Each refusal SHALL exit non-zero with a message naming the setting. In `local` and `test` the strict-only refusals SHALL not apply.

Deployed configuration SHALL never enable the refused settings: no staging or prod overlay, no raw-manifest overlay and no file of the shared chart values SHALL set `GRPC_REFLECTION_ENABLED` or `MOCK_DATA`.

#### Scenario: Reflection is refused in every strict environment

- **WHEN** each Go service's config loads with `ENV` set to `staging`, `stage`, `prod` and `production` in turn and `GRPC_REFLECTION_ENABLED=true`
- **THEN** each load returns an error naming `GRPC_REFLECTION_ENABLED` and the service does not start
- **VERIFIED BY**: `team-chat/internal/config` `TestStrictEnvRefusesReflectionFirst`; `team-verification/internal/config` `TestStrictEnvRefusesReflection`; `team-search/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `team-audit/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`; `team-notification/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `team-promotion/internal/config` `TestReflectionDefaultOffAndRefusedInStrictEnv`; `team-payment/internal/config` `TestReflectionRefusedInStrictEnv`; `team-engagement/internal/config` `TestStrictEnvRefusesReflection`; `team-domain/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `team-order/internal/config` `TestReflectionRefusedInStrictEnv`; `team-identity/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`

#### Scenario: An unrecognised environment fails at load

- **WHEN** team-gateway and team-engagement load with `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** every load is refused with an error naming `ENV`
- **VERIFIED BY**: `team-gateway/internal/config` `TestEnvOutsideBothSetsFailsAtLoad`; `team-engagement/internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Local and test environments allow reflection

- **WHEN** team-engagement loads with `ENV=local` and again with `ENV=test`, each with `GRPC_REFLECTION_ENABLED=true`
- **THEN** both loads succeed and reflection is enabled
- **VERIFIED BY**: `team-engagement/internal/config` `TestLocalAndTestAllowReflection`; `team-domain/internal/config` `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: team-payment refuses mock payments in production

- **WHEN** the team-payment image is started with `ENV=production` and `MOCK_DATA=payment-provider`
- **THEN** the process exits non-zero and its log names `MOCK_DATA`
- **VERIFIED BY**: `team-payment/internal/config` `TestMockDataRefusedBeforeValidation`; `platform-e2e` `features/ops/boot_guard_payment.feature` "team-payment refuses mock payments in production"

#### Scenario: team-gateway refuses mock data in staging

- **WHEN** team-gateway loads with `ENV=staging` and a non-empty `MOCK_DATA`
- **THEN** the load is refused naming `MOCK_DATA` before any other validation
- **VERIFIED BY**: `team-gateway/internal/config` `TestStrictEnvRefusesMockDataFirst`; `team-verification/internal/config` `TestStrictEnvRefusesMockDataFirst`; `team-analytics/internal/config` `TestStrictEnvRefusesMockDataBeforeValidation`

#### Scenario: team-identity refuses the development signing key in production

- **WHEN** the team-identity image is started with `ENV=production` and the development signing key from the local compose file
- **THEN** the process exits non-zero and its log names the signing key
- **VERIFIED BY**: `team-identity/internal/config` `TestStrictEnvRefusesDevSigningKey`; `team-identity/internal/app` `TestRunRefusesDevSigningKeyBeforeConnecting`; `platform-e2e` `features/ops/boot_guard_identity.feature` "team-identity refuses the development signing key in production"

#### Scenario: team-identity refuses an exposed reset token in staging

- **WHEN** the team-identity image is started with `ENV=staging`, its own non-development signing key and `PASSWORD_RESET_EXPOSE_TOKEN=true`
- **THEN** the process exits non-zero and its log names `PASSWORD_RESET_EXPOSE_TOKEN`
- **VERIFIED BY**: `team-identity/internal/config` `TestPasswordResetExposeTokenDefaultsOffAndRefusedInProd`; `platform-e2e` `features/ops/boot_guard_identity.feature` "team-identity refuses an exposed reset token in staging"

#### Scenario: Strict environments refuse missing brokers and log key secret

- **WHEN** team-chat, team-notification, team-payment, team-engagement, team-domain and team-order each load with a strict `ENV` and once with an empty `KAFKA_BROKERS` and once with an empty `LOG_KEY_FP_SECRET`
- **THEN** each of the twelve loads is refused naming the empty variable
- **VERIFIED BY**: `team-chat/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `team-notification/internal/config` `TestLoadRequiresKafkaBrokersAndKeyFPSecretInStrictEnv`; `team-payment/internal/config` `TestStrictEnvRequiresBrokersAuditAndKeySecret`; `team-engagement/internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`; `team-domain/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `team-order/internal/config` `TestStrictEnvRequiresBrokersAndKeySecret`

#### Scenario: team-promotion and team-identity refuse an empty broker list in a strict environment

- **WHEN** team-promotion loads with a strict `ENV` and an empty `KAFKA_BROKERS`, and team-identity loads with a strict `ENV`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`
- **THEN** the team-promotion load is refused naming `KAFKA_BROKERS` and does not mention `LOG_KEY_FP_SECRET`, and the team-identity load is refused naming both variables in one error
- **VERIFIED BY**: `team-promotion/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `team-identity/internal/config` `TestStrictEnvReportsAllRefusals`

#### Scenario: team-domain refuses default storage keys in a strict environment

- **WHEN** team-domain loads with a strict `ENV` and `STORAGE_ACCESS_KEY=minioadmin`, and again with `STORAGE_SECRET_KEY=minioadmin`
- **THEN** each load is refused naming the offending key, and the same values load with `ENV=local`
- **VERIFIED BY**: `team-domain/internal/config` `TestStrictEnvRefusesUnsafeSettings`, `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: Strict environment spellings match in any case

- **WHEN** team-domain loads with `ENV` set to `STAGING`, `Prod` and ` Production ` (surrounding spaces) in turn, each with `GRPC_REFLECTION_ENABLED=true`, and once more with `ENV=Local` and the same flag
- **THEN** the three strict loads are refused naming `GRPC_REFLECTION_ENABLED`, and the `Local` load is accepted
- **VERIFIED BY**: `team-domain/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `team-engagement/internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: ENV and GRPC_PORT have no default

- **WHEN** team-gateway loads with `ENV` unset and team-audit loads with `GRPC_PORT` unset, every other variable valid
- **THEN** the first load is refused naming `ENV` and the second naming `GRPC_PORT`, in `ENV=local` as well as in a strict `ENV` for the second
- **VERIFIED BY**: `team-gateway/internal/config` `TestLoadRequiresEnv`; `team-audit/internal/config` `TestLoadRequiresGRPCPort`

#### Scenario: team-analytics refuses missing GA4 credentials in a strict environment

- **WHEN** the team-analytics consumer loads with a strict `ENV` and an empty `GA4_API_SECRET`, then an empty `GA4_MEASUREMENT_ID`, then an empty `GA4_EXPORT_DATASET`
- **THEN** each load is refused naming the empty variable
- **VERIFIED BY**: `team-analytics/internal/config` `TestStrictEnvRequiresGA4Credentials`, `TestStrictEnvRequiresGA4ExportDataset`, `TestStrictEnvRequiresLogKeyFPSecret`, `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: team-order refuses to start without a database in production

- **WHEN** the team-order image is started with `ENV=production` and no `DATABASE_URL`
- **THEN** the process exits non-zero and its log names `DATABASE_URL`
- **VERIFIED BY**: `team-order/internal/config` `TestLoadRefusesEmptyDatabaseURL`; `platform-e2e` `features/ops/boot_guard_order.feature` "team-order refuses to start without a database in production"

#### Scenario: team-search refuses in-memory storage in production

- **WHEN** the team-search image is started with `ENV=production` and `DATABASE_URL` empty
- **THEN** the process exits non-zero and its log names `DATABASE_URL`, because team-search has no durable-storage switch and no in-memory mode
- **VERIFIED BY**: `team-search/internal/config` `TestServerLoadRequiresDatabaseURL`; `platform-e2e` `features/ops/boot_guard_search.feature` "team-search refuses in-memory storage in production"

#### Scenario: team-search refuses to boot without a reachable database

- **WHEN** the team-search image is started with `ENV=production` and an unreachable `DATABASE_URL`
- **THEN** the process exits non-zero within the 5 s database open bound and its log names the database setting
- **VERIFIED BY**: `team-search/internal/app` `TestRunFailsOnUnreachableDatabase` (subtest `production`); `platform-e2e` `features/ops/boot_guard_search.feature` "team-search refuses to boot without a reachable database in production"

#### Scenario: A required upstream address is refused when empty in every environment

- **WHEN** team-engagement loads with `ENV=local`, and again with `ENV=production`, each with `UPSTREAM_ORDER_ADDR` empty and then with `UPSTREAM_AUDIT_ADDR` empty
- **THEN** all four loads are refused naming the empty address; team-identity and team-verification are covered for `UPSTREAM_AUDIT_ADDR` only
- **VERIFIED BY**: `team-engagement/internal/config` `TestLoadRefusesEmptyOrderAddr`, `TestLoadRefusesEmptyAuditAddr`; `team-verification/internal/app` `TestRunRefusesEmptyAuditAddr`; `team-identity/internal/config` `TestStrictEnvRequiresDependencyAddresses`

#### Scenario: Deployed manifests never enable reflection or mock data

- **WHEN** the staging and prod overlays of every chart-based Go service, the staging and prod raw-manifest overlays and the shared chart values are scanned for `GRPC_REFLECTION_ENABLED` and `MOCK_DATA`
- **THEN** no file sets either key
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`; `platform-e2e` `features/ops/gitops_render.feature` "No deployed overlay enables reflection or mock data"
