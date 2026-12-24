## Why

The consumer tries each GA4 day once, at 03:30 UTC. When BigQuery fails at that minute, or the pod is down, the day is lost
until somebody notices and runs the CLI.

The import trigger shares the listener of `/metrics`, which a Service exposes in the cluster, and checks no caller. Any pod
can start an import. It also accepts today, and an unfinished day would then be recorded as imported and never fetched again.

## What Changes

- An hourly pass, also at start, imports each of the last 7 UTC days that has no row in `ga4_import_runs`. `GA4_IMPORT_AT`
  becomes the time from which yesterday counts as missing. One WARN per pass lists the days that are still missing.
- The trigger gets its own listener on `GA4_IMPORT_TRIGGER_ADDR` (`127.0.0.1:9110`), which must be a loopback address. The
  CLI builds its URL from the same setting. **BREAKING**: `GA4_IMPORT_TRIGGER_URL` is gone.
- The trigger refuses today and later dates with 400.
- An invalid `GA4_IMPORT_AT` stops the start instead of switching the import off with a log line.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `ga4-export-import`: catch-up of missing days, the loopback trigger, refused dates and settings.

## Impact

- `contexts/analytics/analytics` (`internal/ga4import`, `internal/app/consumer.go`, `internal/config`), its README and example
  environment file, and one check in `e2e/scripts/tests/test_gitops_ga4.py`. The manifests name neither the old setting nor
  the new one, so they do not change.
- No proto change and no schema change.

## Non-goals

A token for the trigger: the only caller runs in the same container. A retry table: `ga4_import_runs` already says which days
succeeded. Days older than 7 days, which stay a manual import. GA4 days in Vietnam time.

## Non-functional requirements

- With nothing missing a pass is one query on `ga4_import_runs`.
- A missing day is imported at most one hour after its export exists and `GA4_IMPORT_AT` has passed.
- A day gets 8 minutes in a pass, because the BigQuery client retries a 5xx until its context ends. 7 failing days then take
  56 minutes, less than the hour between two passes. A manual import has no such limit, so a larger day can still be imported.
- Imports run one at a time, as before, and one day is one transaction.

## Data classification

No new field and no new store. The logs hold dates, row counts and the error of the source, no visitor id.

## Threat model

- Asset: the GA4 tables behind the channel funnel, and the BigQuery bill.
- Abuse: another pod calls the trigger again and again. The listener is on loopback, no Service or container port names it,
  and a setting that is not loopback stops the start.
- Abuse: a caller records an unfinished day as imported, so that its sessions are missing for good. The trigger refuses today
  and later dates.
- Residual risk: a process in the same container, or a sidecar in the same pod, can start an import. It gains nothing: an
  import replaces a day with the same export.

## Rollout and rollback

The first start imports up to 7 missing days. In the first week after a GA4 property is linked, and with fixtures, older days
have no export and one WARN per hour is normal. A rollback is a revert.
