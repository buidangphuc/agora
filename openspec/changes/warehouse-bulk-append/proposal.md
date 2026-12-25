## Why

The DuckDB writer checks every row against the whole table (`INSERT ... SELECT ... WHERE NOT EXISTS (same event_id)`), and `event_id` has no index. The cost of a batch grows with the table: a batch of 500 takes 0.18 s on an empty table, 1.4 s on 100,000 rows and 12.1 s on 1,000,000 rows (Apple M4 Pro). One write is bounded at 5 s in the retry arithmetic of the consumer, so a table of that size breaks the bound.

## What Changes

- `Write` and `WriteOrderFacts` read the stored event ids of the batch with one query, drop the stored and the repeated ids (the first one wins) and insert the rest with a plain `INSERT`, in the same transaction.
- The rules do not change: one row per `event_id`, a batch is all or nothing, a late event of an erased user is stored under the pseudonym, and skipped duplicates are counted.

## Capabilities

### Modified Capabilities
- `analytics-service-runtime`

## Impact

`contexts/analytics/analytics/internal/warehouse/duckdb` and the analytics README. No contract, table, event or configuration change.

## Non-goals

- `WriteEngagementFacts` keeps its per-row check: engagement handles one record at a time.
- `UpsertListingSellers` has a primary key and does not change.
- No unique index on `event_id`: existing volumes may hold duplicates.
- `BATCH_MAX_SIZE` and the flush interval stay as they are.

## Non-functional requirements

- A batch of 500 events is written to a table of 1,000,000 rows in under 5 s.
- Lookup then insert is safe while one consumer writes each table. The main batch handler is the only caller of both methods and DuckDB allows one writing process.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- Event ids are bound as query parameters, never put into the SQL text.
- Authorization rules are unchanged.
