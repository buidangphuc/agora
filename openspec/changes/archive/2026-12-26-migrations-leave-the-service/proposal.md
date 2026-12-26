initiative: context-deploy

## Why

A service holds its own SQL and logs in as the owner of its database. Injected SQL can then drop a table, and a service pod can read the login that changes the
schema. This is package A3 of `plans/context-deploy/plan.md`.

## What Changes

- **BREAKING** The SQL moves to `contexts/<context>/migrations/<unit>`. The command `migrate up` and the embedded SQL leave all 13 services.
- One small runner and the SQL of a context make the image `agora-<context>-migrations`. The migrate jobs of compose and the PreSync Jobs run it.
- The database bootstrap makes three roles per database: owner, migrator and service. Roles, grants and the read-only role of `eval` leave the migrations.
- The Job gets its own Secret and ServiceAccount. All database passwords of the cluster are generated; compose keeps fixed local ones.
- Store tests run as the service role on a copy of a migrated database, and each unit checks its own migrations.
- The gate checks the SQL of a new migration.
- **BREAKING** The migrations of each database are joined into one initial file pair (owner, 2026-12-25). It creates the schema and the rows that the old chain ended with; a comparison of
  the complete `pg_dump` of both, with owners, grants and data, showed no difference for any of the 13 databases. Reasons: there is no real data to convert, eight of the old files held an `UPDATE` or `DELETE`
  without `WHERE`, which the new gate refuses, and one file shows the schema of a service at a glance. Other open changes still name the old files, such as `0005_erased_sellers`; that SQL is now part of the initial file.
- Every local database has to be created again: `infra/compose/README.md` and `infra/cluster/README.md`, "Databases from before the single initial migrations".
- The down files are for tests only, so the migration images leave them out.

## Capabilities

### Modified Capabilities
- `go-root-module`, `kyc-documents`, `go-platform-sdk`, `deploy-runtime`, `context-releases`, `eval-service-ops`
- The requirements that named `migrate up` or embedded SQL: `audit-log-query`, `audit-service-runtime`, `chat-service`, `domain-go-sdk`, `engagement-sdk-runtime`,
  `flash-stock-hold`, `identity-service-runtime`, `notification-service-runtime`, `order-service-runtime`, `payment-service-runtime`,
  `promotion-service-runtime`, `referral-service`, `search-service-runtime`, `sharing-service`, `verification-runtime`

## Impact

All Go units with a database, `packages/go`, `infra/docker`, `infra/compose`, `infra/gitops`, `infra/cluster`, `tools/devenv/deploy.py`, the gate.

## Non-goals

- Converting existing databases: there is no real data, so volumes are reset with `docker compose --profile '*' down -v`.
- Squawk (owner, 2026-12-25): it mostly warns about locks on large tables in use, and there is no real data. The gate has its own rule list.
- Repairing a failed migration, and the check between contexts.
- Requirements that only describe Vault, the backup job or the `marketplace` stack. They leave with that stack in another change.

## Non-functional requirements

- A release with only new SQL restarts no service pod.
- A test gets a migrated database without starting a container of its own.

## Data classification

No new data. Database passwords are secrets; they are in no manifest, output or log.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Schema of a service | Injected SQL drops or changes a table | The service role reads and writes rows only |
| Version table | A service marks a migration as done | The service role has no right on it |
| Login of the migrator | A service pod reads it | Own Secret and ServiceAccount, no mounted token |
| Rights | A migration gives a role more rights | The gate refuses grants and roles in SQL, and each unit checks the rights |
