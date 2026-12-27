## ADDED Requirements

### Requirement: Settings refuse unsafe values and have no dependency flags

`config.Load()` SHALL bind Settings with `sdkconfig.Load`. `ENV` SHALL be required with no default. The declared env keys SHALL NOT include `DATABASE_ENABLED`, `KAFKA_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `MOCK_PAYMENTS`, `SHUTDOWN_GRACE_SECONDS` or `UPSTREAM_CALL_TIMEOUT_SECONDS`. `DATABASE_URL`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV: an upstream the service uses has no fallback mode. `GRPC_REFLECTION_ENABLED` SHALL default to false and SHALL be refused when ENV is not `local` or `test`. When ENV is a strict environment (staging, stage, prod, production) `KAFKA_BROKERS` and `LOG_KEY_FP_SECRET` SHALL be required; in a local ENV they SHALL default to `localhost:9092` and the documented local secret. `.env.example` SHALL document every declared key. The payout hold keys `PAYOUT_HOLD_DAYS` and `PAYOUT_HOLD_WINDOW` SHALL keep their validation and their error naming the key.

#### Scenario: A missing ENV refuses to start
- **WHEN** `config.Load()` runs with `ENV` unset and every other required key set
- **THEN** it returns an error that names `ENV`
- **VERIFIED BY**: `payment` `internal/config` `TestLoadRefusesMissingEnv`

#### Scenario: An empty database URL refuses to start in every environment
- **WHEN** `config.Load()` runs with `ENV=local` and `DATABASE_URL` empty
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `payment` `internal/config` `TestLoadRefusesEmptyDatabaseURL`

#### Scenario: Removed keys are not declared
- **WHEN** the env keys declared by `Settings` are listed
- **THEN** none of `DATABASE_ENABLED`, `KAFKA_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `MOCK_PAYMENTS`, `SHUTDOWN_GRACE_SECONDS`, `UPSTREAM_CALL_TIMEOUT_SECONDS` is in the list, and `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED` are
- **VERIFIED BY**: `payment` `internal/config` `TestRemovedKeysAreNotDeclared`

#### Scenario: Reflection is off by default
- **WHEN** `config.Load()` runs with `ENV=local` and `GRPC_REFLECTION_ENABLED` unset
- **THEN** `Settings.ReflectionEnabled` is false and the started server answers a reflection request with `Unimplemented`
- **VERIFIED BY**: `payment` `internal/app` `TestReflectionOffByDefault`

#### Scenario: Reflection is refused in a strict environment
- **WHEN** `config.Load()` runs with `ENV=production` and `GRPC_REFLECTION_ENABLED=true`
- **THEN** it returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `payment` `internal/config` `TestReflectionRefusedInStrictEnv`

#### Scenario: A strict environment requires brokers, upstream addresses and key secret
- **WHEN** `config.Load()` runs with `ENV=staging`, `DATABASE_URL` set, and `KAFKA_BROKERS`, `UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR` and `LOG_KEY_FP_SECRET` unset
- **THEN** it returns one error naming all four keys
- **VERIFIED BY**: `payment` `internal/config` `TestStrictEnvRequiresBrokersAuditAndKeySecret`

#### Scenario: Upstream addresses are required in every environment
- **WHEN** `config.Load()` runs with `ENV=local`, `DATABASE_URL` set, and `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` unset
- **THEN** it returns one error naming both `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR`, and with both set the same input loads with brokers `localhost:9092`
- **VERIFIED BY**: `payment` `internal/config` `TestUpstreamAddrsRequiredInEveryEnv`

#### Scenario: .env.example documents every key
- **WHEN** the keys declared by `Settings` are compared with the keys in `.env.example`
- **THEN** every declared key appears in `.env.example` and no removed key does
- **VERIFIED BY**: `payment` `internal/config` `TestEnvExampleInSync`

## REMOVED Requirements

### Requirement: Settings have no dependency flags and refuse unsafe values

**Reason**: The hold window is no setting any more.
**Migration**: Requirement "Settings refuse unsafe values and have no dependency flags" holds the rest unchanged.
