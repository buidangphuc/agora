## ADDED Requirements

### Requirement: The service level is at least 0.90

`GetDemandForecast` SHALL refuse a `service_level` below 0.90, or one that is not a number, with `INVALID_ARGUMENT` before any Redis read. An unset level (0) SHALL mean 0.95. The safety factor SHALL be 1.28 from 0.90, 1.65 from 0.95 and 2.33 from 0.99, so it never falls when the level rises.

#### Scenario: A service level below 0.90 is refused

- **WHEN** a seller calls `GetDemandForecast` with a `service_level` of 0.8999, 0.5, -0.95 or NaN, and then with 0.90 and with 0
- **THEN** the first four fail `INVALID_ARGUMENT` with "service_level must be at least 0.90" and read nothing from Redis, 0.90 uses the factor 1.28 and 0 uses 1.65
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/forecast_service_level_test.go` `TestServiceLevelBelowTheMinimumIsRefusedWithoutRedisRead`

#### Scenario: The safety factor never falls when the service level rises

- **WHEN** two service levels from 0.90 to 1 are compared on the same forecast
- **THEN** the higher level has a safety factor at least as high as the lower one
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/forecast_service_level_test.go` `TestSafetyFactorNeverFallsOverTheServiceLevelsThatAreAccepted`
