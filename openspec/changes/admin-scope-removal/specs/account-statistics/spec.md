## MODIFIED Requirements

### Requirement: An admin reads the number of new accounts per week
`AccountAdminService.GetAccountStats` SHALL need the permission `insight.view` at the gateway and in `identity`. It SHALL take `from` and `weeks` (default 12, at most 26; anything else fails `INVALID_ARGUMENT`; without `from` the span ends with the current week) and SHALL return one row per week with the Monday as an ISO date and the number of accounts created in it. A week SHALL start on Monday 00:00 in Vietnam. A week without accounts SHALL be returned with 0. Accounts with the role admin or labeler SHALL NOT count. An erased account SHALL still count in the week of its sign-up. The response SHALL hold no personal data.

#### Scenario: Account numbers: Weeks turn at Monday midnight in Vietnam
- **WHEN** accounts are created on Sunday at 16:59:59 UTC and at 17:00:00 UTC, one in a week two weeks later, and an admin, a labeler and an erased account in the first week
- **THEN** the first account and the erased one count in the first week, the second in the next, the week between has 0, and the admin and the labeler count nowhere
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_stats_pg_test.go` `TestAccountStatsWeeks`

#### Scenario: Account numbers: The span is bounded
- **WHEN** an admin asks for 0, 1, 26, 27 and -1 weeks
- **THEN** the first three return 12, 1 and 26 weeks and the last two fail `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_stats_test.go` `TestGetAccountStatsBounds`

#### Scenario: Account numbers: Other callers are refused
- **WHEN** a buyer, a service principal and an anonymous caller ask for the numbers
- **THEN** the first two fail `PERMISSION_DENIED`, the last `UNAUTHENTICATED`, and nothing is read
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_stats_test.go` `TestGetAccountStatsNeedsAdmin`, `edge/gateway/internal/edge/account_stats_test.go` `TestGetAccountStatsIsAdminOnlyAtTheEdge`
