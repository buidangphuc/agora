## MODIFIED Requirements

### Requirement: The cluster reads the forecast store the job writes

In the cluster manifests, `FORECAST_REDIS_URL` of `analytics` SHALL equal `REDIS_URL` of the forecast CronJob.

#### Scenario: The cluster forecast store of the reader is the one of the job

- **WHEN** the manifests of `analytics` and of the forecast job are read
- **THEN** both name the same Redis address and database, and the check fails for an `analytics` manifest without it
- **VERIFIED BY**: `infra/gitops/tests/test_forecast_manifests.py` `test_analytics_reads_the_store_the_forecast_job_writes`
