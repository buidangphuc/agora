# demand-forecast-job Specification

## Purpose
Defines the nightly forecast job that reads the warehouse export, computes a 14-day per-listing demand forecast and publishes it to Redis `fc:v1:seller:*` for `analytics` to serve.

## Requirements

### Requirement: The job reads paid order lines from the warehouse export

`python -m forecast run` SHALL read only `seller_id`, `listing_id`, `quantity`, `occurred_at` and `status` from
`order_facts.parquet` in `INPUT_DIR`, keep lines whose status is `PAID`, `CANCELLED` or `REFUNDED` and whose `occurred_at`, the sale time, falls on a complete day in Vietnam before
the Vietnam date of `AS_OF`, and build one daily series per listing from that listing's first paid day, never reading `buyer_id`.
The units of a day SHALL be the sum of the quantities, never below 0. A listing whose net total is 0 or less SHALL have no series.
The job SHALL exit 0 on success or empty input, 2 on a configuration or input error and 3 on a Redis write failure.

#### Scenario: FNJ-1 Only paid lines before the as-of day are counted

- **WHEN** the job runs with `AS_OF` 2026-11-10T02:45:00Z over an export holding PAID lines on 2026-11-08 and 2026-11-09 for a listing, an unpaid line on 2026-11-09 and a PAID line on 2026-11-10
- **THEN** the listing's series ends on 2026-11-09 and its units equal the sum of the two PAID days only
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_paid_lines.py` `test_only_paid_complete_days`

#### Scenario: FNJ-2 A listing's series starts at its own first sale

- **WHEN** listing A has its first paid line 20 days before `AS_OF` and listing B has its first paid line 5 days before `AS_OF`
- **THEN** A's history is 20 days, B's history is 5 days and B has no leading zero days
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_paid_lines.py` `test_series_starts_at_first_sale`

#### Scenario: FNJ-3 A missing export file is a configuration error

- **WHEN** the job runs and `order_facts.parquet` is missing from `INPUT_DIR`
- **THEN** the process exits with code 2, names the missing file on stderr and writes no Redis key
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_missing_export_file_exits_2_and_writes_no_key`

#### Scenario: FNJ-4 An export without a required column is rejected

- **WHEN** the job runs over an `order_facts.parquet` that has no `status` column
- **THEN** the process exits with code 2 and writes no Redis key
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_paid_lines.py` `test_missing_column_exits_2`

#### Scenario: FNJ-5 An unreachable Redis fails the run

- **WHEN** the job runs and Redis refuses the connection
- **THEN** the process exits with code 3 and `fc:v1:meta` is not written
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_redis_down_exits_3`

#### Scenario: FNJ-21 The forecast counts net units

- **WHEN** a seller's listing has paid orders of 3 and 2 units, the order of 2 is cancelled, the only order of another listing is cancelled, and the job runs on the export for the next day
- **THEN** the p50 of the first listing is 3 on every day and the second listing has no key
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_contract_test.go` `TestTheSaleAndTheCancelThatOrderProducesBecomeOppositeFacts`; `contexts/analytics/forecast/tests/test_extract_net_units.py` `test_the_job_forecasts_the_net_units_and_skips_a_cancelled_listing`

#### Scenario: FNJ-22 A cancel lowers the day of the sale

- **WHEN** a listing sold 5 units on 2026-11-08 and an order of 2 of them has a CANCELLED row dated on that day
- **THEN** the series has 3 units on 2026-11-08
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_net_units.py` `test_cancel_lowers_the_sale_day`

#### Scenario: FNJ-23 A day is never negative

- **WHEN** the export holds a CANCELLED row of 2 units on a day without its PAID row, and PAID rows on other days
- **THEN** that day counts 0 units and the other days are unchanged
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_net_units.py` `test_a_day_is_never_negative`

#### Scenario: FNJ-24 A fully cancelled listing has no series

- **WHEN** every sale of a listing is cancelled
- **THEN** the job writes no key for the listing and counts it in no summary field
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_extract_net_units.py` `test_fully_cancelled_listing_has_no_series`

#### Scenario: FNJ-25 A sale after 17:00 UTC counts on the next day

- **WHEN** a listing has paid lines at 2026-11-07T16:59:00Z and 2026-11-07T18:00:00Z
- **THEN** its series has the first line on 2026-11-07 and the second on 2026-11-08
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_vietnam_day.py` `test_a_sale_after_17_utc_counts_on_the_next_day`

### Requirement: The job writes one forecast key per listing

For every listing with a net total above 0 units in the window, the job SHALL write the JSON payload to
`fc:v1:seller:<seller_id>:<listing_id>` with a TTL of `REDIS_TTL_SECONDS` (default 172800 s). The payload SHALL hold `seller_id`,
`listing_id`, `model_version`, `generated_at` (UTC), `is_cold_start` and `daily_forecasts` of exactly `HORIZON_DAYS` (default 14)
`{date, p10, p50, p90}` entries starting on the Vietnam date of `AS_OF`, with `0 <= p10 <= p50 <= p90`. The job SHALL never delete keys.

#### Scenario: FNJ-6 A listing with history gets a 14-day key

- **WHEN** the job runs over an export where listing L of seller S has 30 days of paid lines
- **THEN** Redis holds `fc:v1:seller:S:L` with 14 `daily_forecasts` dated `date(AS_OF)` to `date(AS_OF)+13`, each with `0 <= p10 <= p50 <= p90`
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_listing_key_payload_and_ttl`; `contexts/analytics/forecast/tests/test_payload_contract.py` `test_listing_payload_matches_the_shared_golden`

#### Scenario: FNJ-7 Keys expire after 48 hours

- **WHEN** the job has written a listing key
- **THEN** the key's TTL is between 172700 and 172800 seconds
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_listing_key_payload_and_ttl`

#### Scenario: FNJ-8 A listing without paid lines gets no key

- **WHEN** the job runs and listing X has no PAID line in the window
- **THEN** Redis holds no `fc:v1:seller:*:X` key after the run
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_listing_key_payload_and_ttl`

#### Scenario: FNJ-9 A rerun with the same inputs gives the same numbers

- **WHEN** the job runs twice over the same export with the same `AS_OF`
- **THEN** the `daily_forecasts` of every key are identical between the two runs
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_determinism.py` `test_same_input_same_output`

#### Scenario: FNJ-10 A failed run deletes no earlier key

- **WHEN** a run exits with code 2 or 3 after an earlier successful run
- **THEN** every key of the earlier run is still present with its earlier payload
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_failed_run_keeps_old_keys`

#### Scenario: FNJ-26 The forecast starts after the last complete day in Vietnam

- **WHEN** the job runs with `AS_OF` 2026-11-09T18:00:00Z, which is 01:00 on 2026-11-10 in Vietnam, over paid lines at 2026-11-09T16:00:00Z and 2026-11-09T17:30:00Z
- **THEN** the series ends on 2026-11-09 without the second line, and the first forecast day is 2026-11-10
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_vietnam_day.py` `test_the_forecast_starts_after_the_last_complete_vietnam_day`

### Requirement: The model label names the model that ran

The job SHALL backtest the global LightGBM quantile model and the seasonal-naive baseline on the same holdout of the last
`BACKTEST_DAYS` (default 14) complete days, pooling WAPE over listings with at least `MIN_HISTORY_DAYS_FOR_ML` days before the
holdout, and SHALL forecast non-cold listings with LightGBM only when its WAPE is strictly lower than the baseline's. Every
payload and `fc:v1:meta` SHALL carry `model_version` `lgbm_quantile_v1` when LightGBM produced the numbers and `seasonal_naive_v1`
otherwise. A listing with fewer than `MIN_HISTORY_DAYS_FOR_ML` days of history SHALL get the baseline and `is_cold_start=true`.

#### Scenario: FNJ-11 LightGBM is used only when it beats the baseline

- **WHEN** the backtest WAPE of LightGBM is lower than that of the baseline on a synthetic series with a strong weekly trend
- **THEN** non-cold payloads carry `model_version` `lgbm_quantile_v1` and meta carries the same value
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_model_selection.py` `test_lgbm_wins_on_trend`

#### Scenario: FNJ-12 The baseline is labelled when LightGBM does not win

- **WHEN** the backtest WAPE of LightGBM is equal to or higher than the baseline's, or no listing is eligible for the backtest
- **THEN** every payload and meta carry `model_version` `seasonal_naive_v1` and no payload carries `lgbm_quantile_v1`
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_model_selection.py` `test_baseline_labelled_when_not_beaten`

#### Scenario: FNJ-13 A short history is a cold start

- **WHEN** listing C has 5 days of history and `MIN_HISTORY_DAYS_FOR_ML` is 14
- **THEN** C's payload has `is_cold_start` true, `model_version` `seasonal_naive_v1` and 14 daily points
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_model_selection.py` `test_short_history_is_cold_start`

#### Scenario: FNJ-14 A label never overstates the model

- **WHEN** the job runs on the local stack export
- **THEN** a payload carries `lgbm_quantile_v1` only if meta `wape` is lower than meta `baseline_wape`
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_model_selection.py` `test_label_never_overstates_model`; `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_every_published_label_agrees_with_the_published_errors`

### Requirement: The job records a run summary

After writing all listing keys, the job SHALL write `fc:v1:meta` (TTL `REDIS_TTL_SECONDS`) with `model_version`, `generated_at`,
`as_of`, `horizon_days`, `listings`, `cold_starts`, `wape` (chosen model, null when no listing was eligible), `baseline_wape`
and `status`, and SHALL print the same JSON as one stdout line. An export with no listing above 0 net units in the window SHALL give status
`empty`, no listing key, no `fc:v1:meta` write, and exit code 0.

#### Scenario: FNJ-15 The summary counts the run

- **WHEN** the job runs over an export with 3 listings of which 1 is a cold start
- **THEN** `fc:v1:meta` has `listings` 3, `cold_starts` 1, `status` `ok`, and the stdout JSON line equals it
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_summary_counts_the_run`

#### Scenario: FNJ-16 An empty export writes nothing and succeeds

- **WHEN** the job runs over an export with zero rows
- **THEN** the process exits 0 with stdout status `empty`, and Redis DB 3 holds no new `fc:v1` key
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_cli_exit_codes.py` `test_empty_export_writes_nothing`

#### Scenario: FNJ-17 The summary carries no row data

- **WHEN** the job has finished a run
- **THEN** neither `fc:v1:meta` nor the stdout line contains a buyer id, order id or event id
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_run_summary.py` `test_summary_has_only_aggregates`

### Requirement: The job runs as a hardened nightly batch

The repo SHALL ship a non-root image whose entrypoint is `python -m forecast`, a docker-compose service `forecast` in profile
`forecast` that mounts `analytics_data` read-only and writes Redis DB 3, and a gitops CronJob `forecast` scheduled
`45 2 * * *` that forbids concurrent runs, runs non-root with a read-only root filesystem, mounts the export read-only and is
admitted by a NetworkPolicy allowing only DNS and valkey. The root `AGENTS.md` SHALL list forecast and the repo SHALL
carry a `FEATURES.yaml`, a check of the unit `forecast` in the job `python` of `tools/asdlc/ci_local.sh` and a `.env.example` that matches the settings.

#### Scenario: FNJ-18 The compose job runs as a non-root user

- **WHEN** `docker compose --profile forecast run --rm forecast` starts
- **THEN** the container user id is 1001 and the export mount is read-only
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_forecast_job_reads_the_export_read_only_as_a_non_root_user`

#### Scenario: FNJ-19 The CronJob is scheduled after the export and isolated

- **WHEN** the gitops forecast manifests are rendered
- **THEN** the CronJob schedule is `45 2 * * *`, `concurrencyPolicy` is `Forbid`, the pod has `runAsNonRoot` true and `readOnlyRootFilesystem` true, the `analytics-data` volume is `readOnly`, and the NetworkPolicy has no ingress and egress only to DNS and valkey port 6379
- **VERIFIED BY**: `infra/gitops/tests/test_forecast_manifests.py` `test_cronjob_runs_after_the_export_locked_down_on_a_read_only_volume`

#### Scenario: FNJ-20 A settings drift fails the gate

- **WHEN** a setting is added to `forecast/config.py` without a line in `.env.example`
- **THEN** the repo's drift test fails and names the missing variable
- **VERIFIED BY**: `contexts/analytics/forecast/tests/test_env_example.py` `test_env_example_matches_settings`
