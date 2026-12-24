## Why

`WAREHOUSE_DRIVER=bigquery` selects a second warehouse that nobody runs. It only writes: the query RPCs, the Parquet export,
the retention of tracking events and the erasure of a user do not exist for it. A consumer started with it would keep the
data of erased buyers. Every new warehouse column has to be declared and tested twice for it.

## What Changes

- The BigQuery warehouse writer and its tests are deleted.
- `WAREHOUSE_DRIVER`, `BIGQUERY_DATASET` and `BIGQUERY_TABLE` are no longer settings. A leftover value has no effect.
- The consumer always opens DuckDB, so it always serves the query RPCs and always runs the listing, engagement and erasure
  consumers. Its readiness follows the DuckDB ping only.
- The warehouse schema has one type per column.
- The GA4 import still reads the GA4 export from BigQuery. `BIGQUERY_PROJECT` stays for it and is optional.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `tracking`: one DuckDB file instead of a swappable warehouse; the schema scenarios name DuckDB only.
- `analytics-service-runtime`: no driver rule in the settings, no health-only mode.
- `ga4-export-import`: `ga4_sessions` has one writer.
- `loop-event-storage`: the text names the DuckDB writer only.

## Impact

- `contexts/analytics/analytics`, two manifests in `infra/gitops/platform/analytics`, two comments in `analytics.proto`, one
  e2e job runner that set the variable for a job that does not read it. `e2e/tests/e2e/flows/recsys_job_driver.py` still sets
  it, without effect: the `tdd` gate refuses an e2e test file that is first changed after code of the same branch.
- No message or RPC changes. No DuckDB schema change.
- `go.mod` keeps the BigQuery client: `internal/ga4import/bigquery.go` uses it.

## Non-goals

A new production warehouse. The GA4 import source. The text of `recommendations` about the warehouse that `recsys` reads.

## Non-functional requirements

- No change in throughput or start time: the DuckDB path is the one that ran before.
- The consumer binary has one code path from Kafka to the warehouse, which the existing tests run on real DuckDB.

## Data classification

No new field and no new store. `tracking_events`, `order_facts`, `engagement_facts` and `ga4_sessions` keep their class,
purpose and retention, and stay in DuckDB and its Parquet export only.

## Threat model

- Asset: the behaviour and orders of a buyer who asked for erasure.
- Abuse: a wrong driver value sends personal data to a store without erasure or retention. The value is no longer read.
- Residual risk: a dataset that somebody created with the old driver is not deleted by this change. None exists: the driver
  was never deployed.

## Rollout and rollback

Remove the variable from the manifests together with the new image; the order does not matter, because an unknown variable is
ignored and the default was `duckdb`. A rollback is a revert. No data moves.
