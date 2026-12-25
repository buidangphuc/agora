## REMOVED Requirements

### Requirement: Services refuse unsafe configuration in staging and production and an unrecognised ENV

**Reason**: `identity` has no `PASSWORD_RESET_EXPOSE_TOKEN` any more, so there is nothing to refuse. The other refusals are unchanged.

**Migration**: Replaced by "Services refuse unsafe settings in strict environments and an unrecognised ENV" in this capability.

## ADDED Requirements

### Requirement: Services refuse unsafe settings in strict environments and an unrecognised ENV

When `ENV` is `staging`, `stage`, `prod` or `production` (any case; a strict environment), every Go service SHALL refuse to start with `GRPC_REFLECTION_ENABLED=true` and SHALL report the offending setting by name. An `ENV` outside `local`, `test` and the strict set SHALL fail the load with an error naming `ENV`. Per service, in a strict environment:
- `payment`, `verification`, `gateway` and the `analytics` consumer and ga4-relay SHALL refuse a non-empty `MOCK_DATA` before any other validation; local and test environments SHALL accept it.
- `identity` SHALL refuse the committed development signing key (by public-key fingerprint, whatever the `JWT_KID`), `JWT_KID=dev-2026`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`, reporting every refusal of one start together.
- `chat`, `notification`, `promotion`, `payment`, `engagement`, `listing` and `order` SHALL refuse an empty `KAFKA_BROKERS`; `chat`, `notification`, `payment`, `engagement`, `listing`, `order`, `search` (indexer) and the `analytics` consumer and ga4-relay SHALL refuse an empty `LOG_KEY_FP_SECRET`. `promotion` has no `LOG_KEY_FP_SECRET` requirement.
- `listing` SHALL refuse `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY` equal to `minioadmin`.
- `analytics` SHALL refuse an empty `GA4_API_SECRET`, `GA4_MEASUREMENT_ID` or `GA4_EXPORT_DATASET`.

In every `ENV`, including `local`, every Go service that uses Postgres SHALL refuse an empty `DATABASE_URL` or an unreachable database (no durable-storage switch and no in-memory mode). Every Go service SHALL refuse an empty address for each upstream it calls, per this table (a service not listed for an address does not read it):

| Address | Required by |
|---|---|
| `UPSTREAM_AUDIT_ADDR` | `verification`, `promotion`, `payment`, `engagement`, `listing`, `order`, `identity` |
| `UPSTREAM_ORDER_ADDR` | `payment`, `engagement` |
| `UPSTREAM_LISTING_ADDR` | `order`, `promotion`, `notification` |
| `UPSTREAM_PROMOTION_ADDR` | `order` |
| `UPSTREAM_IDENTITY_ADDR` | `order`, `notification` |
| `UPSTREAM_AI_ADDR` | `listing`, `search` indexer |

The `identity` session store is `identity`'s own Postgres tables, reached through `DATABASE_URL`; it is not a separate deploy setting and has no address key. `ENV` and `GRPC_PORT` SHALL have no default: an unset or empty value is refused in every `ENV`. Each refusal SHALL exit non-zero with a message naming the setting. In `local` and `test` the strict-only refusals SHALL not apply.

Deployed configuration SHALL never enable the refused settings: no values file, no raw manifest and no chart default SHALL set `GRPC_REFLECTION_ENABLED` or `MOCK_DATA`.

#### Scenario: Reflection is refused in every strict environment

- **WHEN** each Go service's config loads with `ENV` set to `staging`, `stage`, `prod` and `production` in turn and `GRPC_REFLECTION_ENABLED=true`
- **THEN** each load returns an error naming `GRPC_REFLECTION_ENABLED` and the service does not start
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRefusesReflectionFirst`; `contexts/identity/verification/internal/config` `TestStrictEnvRefusesReflection`; `contexts/catalog/search/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `contexts/audit/audit/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`; `contexts/messaging/notification/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `contexts/growth/promotion/internal/config` `TestReflectionDefaultOffAndRefusedInStrictEnv`; `contexts/payment/payment/internal/config` `TestReflectionRefusedInStrictEnv`; `contexts/community/engagement/internal/config` `TestStrictEnvRefusesReflection`; `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/ordering/order/internal/config` `TestReflectionRefusedInStrictEnv`; `contexts/identity/identity/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`

#### Scenario: An unrecognised environment fails at load

- **WHEN** `gateway` and `engagement` load with `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** every load is refused with an error naming `ENV`
- **VERIFIED BY**: `edge/gateway/internal/config` `TestEnvOutsideBothSetsFailsAtLoad`; `contexts/community/engagement/internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Local and test environments allow reflection

- **WHEN** `engagement` loads with `ENV=local` and again with `ENV=test`, each with `GRPC_REFLECTION_ENABLED=true`
- **THEN** both loads succeed and reflection is enabled
- **VERIFIED BY**: `contexts/community/engagement/internal/config` `TestLocalAndTestAllowReflection`; `contexts/catalog/listing/internal/config` `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: payment refuses mock payments in production

- **WHEN** the `payment` image is started with `ENV=production` and `MOCK_DATA=payment-provider`
- **THEN** the process exits non-zero and its log names `MOCK_DATA`
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestMockDataRefusedBeforeValidation`; `contexts/payment/payment/internal/app/run_test.go` `TestMockPaymentRefusedWithoutMockData`; `contexts/payment/payment/internal/app/boot_exit_test.go` `TestServerBinaryExitsNonZeroNamingTheBadSetting`

#### Scenario: gateway refuses mock data in staging

- **WHEN** `gateway` loads with `ENV=staging` and a non-empty `MOCK_DATA`
- **THEN** the load is refused naming `MOCK_DATA` before any other validation
- **VERIFIED BY**: `edge/gateway/internal/config` `TestStrictEnvRefusesMockDataFirst`; `contexts/identity/verification/internal/config` `TestStrictEnvRefusesMockDataFirst`; `contexts/analytics/analytics/internal/config` `TestStrictEnvRefusesMockDataBeforeValidation`

#### Scenario: identity refuses the development signing key in production

- **WHEN** the `identity` image is started with `ENV=production` and the development signing key from the local compose file
- **THEN** the process exits non-zero and its log names the signing key
- **VERIFIED BY**: `contexts/identity/identity/internal/config/config_test.go` `TestStrictEnvRefusesDevSigningKey`; `contexts/identity/identity/internal/app/run_test.go` `TestRunRefusesDevSigningKeyBeforeConnecting`; `contexts/identity/identity/cmd/server/dev_signing_key_test.go` `TestServerExitsNonZeroOnDevSigningKey`

#### Scenario: Strict environments refuse missing brokers and log key secret

- **WHEN** `chat`, `notification`, `payment`, `engagement`, `listing` and `order` each load with a strict `ENV` and once with an empty `KAFKA_BROKERS` and once with an empty `LOG_KEY_FP_SECRET`
- **THEN** each of the twelve loads is refused naming the empty variable
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `contexts/messaging/notification/internal/config` `TestLoadRequiresKafkaBrokersAndKeyFPSecretInStrictEnv`; `contexts/payment/payment/internal/config` `TestStrictEnvRequiresBrokersAuditAndKeySecret`; `contexts/community/engagement/internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`; `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/ordering/order/internal/config` `TestStrictEnvRequiresBrokersAndKeySecret`

#### Scenario: promotion and identity refuse an empty broker list in a strict environment

- **WHEN** `promotion` loads with a strict `ENV` and an empty `KAFKA_BROKERS`, and `identity` loads with a strict `ENV`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`
- **THEN** the `promotion` load is refused naming `KAFKA_BROKERS` and does not mention `LOG_KEY_FP_SECRET`, and the `identity` load is refused naming both variables in one error
- **VERIFIED BY**: `contexts/growth/promotion/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `contexts/identity/identity/internal/config` `TestStrictEnvReportsAllRefusals`

#### Scenario: listing refuses default storage keys in a strict environment

- **WHEN** `listing` loads with a strict `ENV` and `STORAGE_ACCESS_KEY=minioadmin`, and again with `STORAGE_SECRET_KEY=minioadmin`
- **THEN** each load is refused naming the offending key, and the same values load with `ENV=local`
- **VERIFIED BY**: `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`, `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: Strict environment spellings match in any case

- **WHEN** `listing` loads with `ENV` set to `STAGING`, `Prod` and ` Production ` (surrounding spaces) in turn, each with `GRPC_REFLECTION_ENABLED=true`, and once more with `ENV=Local` and the same flag
- **THEN** the three strict loads are refused naming `GRPC_REFLECTION_ENABLED`, and the `Local` load is accepted
- **VERIFIED BY**: `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/community/engagement/internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: ENV and GRPC_PORT have no default

- **WHEN** `gateway` loads with `ENV` unset and `audit` loads with `GRPC_PORT` unset, every other variable valid
- **THEN** the first load is refused naming `ENV` and the second naming `GRPC_PORT`, in `ENV=local` as well as in a strict `ENV` for the second
- **VERIFIED BY**: `edge/gateway/internal/config` `TestLoadRequiresEnv`; `contexts/audit/audit/internal/config` `TestLoadRequiresGRPCPort`

#### Scenario: analytics refuses missing GA4 credentials in a strict environment

- **WHEN** the `analytics` consumer loads with a strict `ENV` and an empty `GA4_API_SECRET`, then an empty `GA4_MEASUREMENT_ID`, then an empty `GA4_EXPORT_DATASET`
- **THEN** each load is refused naming the empty variable
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config` `TestStrictEnvRequiresGA4Credentials`, `TestStrictEnvRequiresGA4ExportDataset`, `TestStrictEnvRequiresLogKeyFPSecret`, `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: order refuses to start without a database in production

- **WHEN** the `order` image is started with `ENV=production` and no `DATABASE_URL`
- **THEN** the process exits non-zero and its log names `DATABASE_URL`
- **VERIFIED BY**: `contexts/ordering/order/internal/config/config_test.go` `TestLoadRefusesEmptyDatabaseURL`; `contexts/ordering/order/cmd/server/boot_exit_test.go` `TestServerExitsNonZeroWithoutDatabaseURL`

#### Scenario: search refuses in-memory storage in production

- **WHEN** the `search` image is started with `ENV=production` and `DATABASE_URL` empty
- **THEN** the process exits non-zero and its log names `DATABASE_URL`, because `search` has no durable-storage switch and no in-memory mode
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestServerLoadRequiresDatabaseURL`; `e2e` `contexts/catalog/search/internal/config/config_test.go` `TestServerLoadRequiresDatabaseURL`

#### Scenario: search refuses to boot without a reachable database

- **WHEN** the `search` image is started with `ENV=production` and an unreachable `DATABASE_URL`
- **THEN** the process exits non-zero within the 5 s database open bound and its log names the database setting
- **VERIFIED BY**: `contexts/catalog/search/internal/app/server_test.go` `TestRunFailsOnUnreachableDatabase`; `contexts/catalog/search/internal/app/boot_exit_test.go` `TestServerExitsNonZeroWithoutDatabaseURL`

#### Scenario: A required upstream address is refused when empty in every environment

- **WHEN** `engagement` loads with `ENV=local`, and again with `ENV=production`, each with `UPSTREAM_ORDER_ADDR` empty and then with `UPSTREAM_AUDIT_ADDR` empty
- **THEN** all four loads are refused naming the empty address; `identity` and `verification` are covered for `UPSTREAM_AUDIT_ADDR` only
- **VERIFIED BY**: `contexts/community/engagement/internal/config` `TestLoadRefusesEmptyOrderAddr`, `TestLoadRefusesEmptyAuditAddr`; `contexts/identity/verification/internal/app` `TestRunRefusesEmptyAuditAddr`; `contexts/identity/identity/internal/config` `TestStrictEnvRequiresDependencyAddresses`

#### Scenario: Deployed manifests never enable reflection or mock data

- **WHEN** `services/`, `envs/`, the chart defaults and the raw manifests of `analytics` and search-indexer are scanned for `GRPC_REFLECTION_ENABLED` and `MOCK_DATA`
- **THEN** no file sets either key
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`; `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`
