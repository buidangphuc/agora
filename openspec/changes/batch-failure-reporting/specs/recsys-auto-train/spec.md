## ADDED Requirements

### Requirement: A refused or failed run keeps the serving generation alive

When a run is refused (configuration, dataset, snapshot or registry pre-flight) or fails at any later step, the job SHALL refresh the TTL of every key of the serving and previous generations to `RECS_CACHE_TTL_SECONDS` and SHALL then raise the original error, so the exit code is unchanged. A refresh that fails SHALL be logged and SHALL NOT replace the original error. A run whose settings cannot be parsed is excluded: it has no store address to use.

#### Scenario: A refused run refreshes the serving TTL

- **WHEN** the job runs with no governed dataset, or with the registry unreachable, while `recs:v1:serving` names `g2`
- **THEN** the job exits non-zero with the original error and the keys of `g2` and of the previous generation have a TTL of 172800 s again
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_refused_run_without_a_dataset_refreshes_the_serving_ttl`, `platform-recsys/tests/test_pipeline_failures.py` `test_run_with_the_registry_down_refreshes_the_serving_ttl`

#### Scenario: A run that fails during training refreshes the serving TTL

- **WHEN** the ALS trainer raises while `recs:v1:serving` names `g2`
- **THEN** the error is raised and the keys of `g2` and of the previous generation have a TTL of 172800 s again
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_failed_training_refreshes_the_serving_ttl`

#### Scenario: A failed refresh does not hide the run error

- **WHEN** the run is refused and Redis is down
- **THEN** the error raised is the refusal, not the Redis error
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_a_failed_refresh_does_not_replace_the_run_error`

### Requirement: An evaluation read error is not an empty holdout

An error while reading the interactions for the evaluation split SHALL fail the run with exit 1. The decision `skipped` SHALL be used only when the interactions were read and the split left no test event.

#### Scenario: Unreadable evaluation timestamps fail the run

- **WHEN** reading the timestamped interactions raises
- **THEN** the job exits 1, registers no version, publishes nothing and does not report `skipped`
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_a_timestamp_read_error_is_not_an_empty_holdout`, `platform-recsys/tests/test_pipeline_failures.py` `test_a_run_that_cannot_read_its_timestamps_exits_1`

### Requirement: A failure after the serving switch does not reject the served generation

Once `recs:v1:serving` names the new generation, a failure while reading the pointers, deleting older generations or refreshing TTLs SHALL be logged and SHALL NOT fail the publish: the job SHALL still `apply` every published model. A failed step SHALL NOT stop the other steps, and when the pointers cannot be read no generation SHALL be deleted.

#### Scenario: A cleanup failure keeps the promotion

- **WHEN** Qdrant or Redis fails while older generations are dropped after the switch
- **THEN** serving names the new generation, its version is tagged `gate.outcome=promoted` and is `champion`, the log names the failed step and the run decision is `promoted`
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_a_cleanup_failure_after_the_switch_does_not_reject_the_generation`

#### Scenario: A failed prune still refreshes the kept generations

- **WHEN** deleting an old Qdrant collection fails after the switch
- **THEN** the previous generation's keys have a TTL of 172800 s again
- **VERIFIED BY**: `platform-recsys/tests/test_pipeline_failures.py` `test_a_failed_prune_still_refreshes_the_kept_generations`
