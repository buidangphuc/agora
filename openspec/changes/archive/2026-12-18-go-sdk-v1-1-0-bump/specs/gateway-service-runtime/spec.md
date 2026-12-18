## REMOVED Requirements

### Requirement: Strict environments refuse missing or unsafe configuration
**Reason**: An unrecognised `ENV` now fails at load (go-sdk v1.1.0 `config.Runtime.Validate`), and the scenario "An environment outside both sets refuses only reflection" cannot be renamed in place.
**Migration**: The rules live in the same capability under requirement "Strict environments refuse missing or unsafe configuration and an unrecognised ENV fails at load".

## ADDED Requirements

### Requirement: Strict environments refuse missing or unsafe configuration and an unrecognised ENV fails at load

WHEN `ENV` is staging, stage, prod or production, `config.Load` SHALL refuse a missing `KAFKA_BROKERS` and a non-empty `MOCK_DATA`, and SHALL name the offending key. `MOCK_DATA` SHALL be refused before any other validation error is reported. In every `ENV`, a `MOCK_DATA` adapter name the gateway does not declare SHALL fail `app.Run` before a port is opened. The refusal of `GRPC_REFLECTION_ENABLED=true` applies to every `ENV` other than `local` and `test`. An `ENV` outside `local`, `test`, `staging`, `stage`, `prod` and `production` (the four strict names matched case-insensitively), for example `dev`, SHALL fail `Load` with an error that names `ENV`, whatever the other settings are.

#### Scenario: Kafka brokers are required in a strict environment
- **WHEN** config loads with `ENV=prod` and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: team-gateway `internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: Mock data is refused in a strict environment before other errors
- **WHEN** config loads with `ENV=staging`, `MOCK_DATA=cockpit` and `GRPC_PORT` unset
- **THEN** the error names `MOCK_DATA` and is reported ahead of the `GRPC_PORT` error
- **VERIFIED BY**: team-gateway `internal/config` `TestStrictEnvRefusesMockDataFirst`

#### Scenario: An environment outside both sets fails at load
- **WHEN** config loads with `ENV=dev`, `GRPC_PORT=8080` and `JWKS_URL` set, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** each `Load` returns an error naming `ENV`
- **VERIFIED BY**: team-gateway `internal/config` `TestEnvOutsideBothSetsFailsAtLoad`

#### Scenario: An undeclared mock adapter fails boot locally
- **WHEN** `Run` starts with `ENV=local` and `MOCK_DATA=payments`
- **THEN** `Run` returns an error naming `payments` within 2 s and the listen port accepts no connection
- **VERIFIED BY**: team-gateway `internal/app` `TestUnknownMockAdapterFailsBoot`
