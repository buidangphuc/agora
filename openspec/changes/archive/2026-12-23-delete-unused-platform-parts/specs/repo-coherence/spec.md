## ADDED Requirements

### Requirement: The local gate compares with a base that exists

`scripts/asdlc/ci_local.sh` SHALL compare with `BASE`, `origin/main` by default. When `BASE` does not name a commit it SHALL exit 2 before any job runs, so that a missing base never reads as "nothing changed". The `proto` job SHALL accept any ref, including a remote-tracking branch.

#### Scenario: An unknown base stops the local gate
- **WHEN** the gate runs with `BASE=no-such-ref`
- **THEN** it exits 2, names the ref on stderr and runs no job
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_an_unknown_base_fails_before_any_job`

#### Scenario: The local gate defaults to origin/main
- **WHEN** the gate runs without `BASE`, first in a clone without `origin/main` and then in one with it
- **THEN** the first run exits 2 and names `origin/main`, and the second reports `base=origin/main`
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_the_default_base_is_origin_main`

#### Scenario: The proto job finds a breaking change against origin/main
- **WHEN** a field of a message is deleted after the commit that `origin/main` names, and the `proto` job runs
- **THEN** the job fails and names the deleted field
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_the_proto_job_compares_with_a_remote_tracking_base`
