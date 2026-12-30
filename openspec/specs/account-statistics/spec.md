# account-statistics Specification

## Purpose
How many accounts were opened per week and how buyers answered the question about personalisation, as counts without any personal data, and who may read them.

## Requirements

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

### Requirement: An admin reads the personalisation answers
The same call SHALL return how many accounts accepted personalisation, refused it or never answered, by the latest `PERSONALIZATION` record of each account. Erased accounts and accounts with the role admin or labeler SHALL NOT count.

#### Scenario: Account numbers: The latest answer counts
- **WHEN** one user accepts, one accepts and then refuses, one answers only for analytics, one does nothing, and one accepts and is erased
- **THEN** the counts are 1 accepted, 1 refused and 2 without an answer
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_stats_pg_test.go` `TestAccountStatsPersonalisation`

#### Scenario: Account numbers: New accounts and answers reach the admin
- **WHEN** three buyers sign up, one accepts personalisation, one refuses and one does nothing
- **THEN** the numbers of the admin rise by at least three new accounts and by at least one in each of the three counts, and the cockpit shows the panel
