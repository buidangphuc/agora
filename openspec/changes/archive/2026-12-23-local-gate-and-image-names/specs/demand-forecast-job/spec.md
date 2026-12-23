## MODIFIED Requirements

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
