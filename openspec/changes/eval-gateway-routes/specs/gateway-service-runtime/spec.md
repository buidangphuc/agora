## ADDED Requirements

### Requirement: The eval upstream address is required

`internal/config` SHALL declare `UPSTREAM_EVAL_ADDR` (team-eval gRPC port `50067`) for team-eval's `LabelingService`, `EvalAdminService` and `FeedbackService`. The key SHALL be required in every `ENV`: an empty value SHALL be refused naming the key, with no default substituted and no disabled mode. `.env.example` SHALL list it, and the gateway service in `docker-compose.services.yaml` SHALL set it.

#### Scenario: An empty eval address is rejected
- **WHEN** config loads with `UPSTREAM_EVAL_ADDR` set to the empty string
- **THEN** `Load` returns an error naming `UPSTREAM_EVAL_ADDR`
- **VERIFIED BY**: team-gateway `internal/config` `TestLoadRefusesEmptyUpstreamAddr`

#### Scenario: The eval address is listed in the env example
- **WHEN** the declared env keys of Settings and the keys of `.env.example` are compared
- **THEN** both contain `UPSTREAM_EVAL_ADDR` and the sets are equal
- **VERIFIED BY**: team-gateway `internal/config` `TestEvalAddrListedInEnvExample_gatewayServiceRuntime_EnvExampleListsIt`

#### Scenario: The eval address is set in the compose file
- **WHEN** the gateway service block in `docker-compose.services.yaml` is read
- **THEN** it sets `UPSTREAM_EVAL_ADDR` to the team-eval service address on port 50067
- **VERIFIED BY**: platform-e2e `security/eval_gateway_routes.feature` (stack starts and eval routes answer)
