## ADDED Requirements

### Requirement: The Go cache of the CI has a limit

After its checks, red or green, the job `go` SHALL delete the build results that were not used for the longest time until at most 5 GB stay. It SHALL touch only a cache in the cache volume of the CI.

#### Scenario: The Go cache stays below its limit

- **WHEN** the build results take more than the limit after a job
- **THEN** those that were not used for the longest time go, the others stay, and the log says how much went
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_the_go_cache_loses_what_was_not_used_for_the_longest_time`

#### Scenario: The cache of a person is not touched

- **WHEN** the checks of Go run outside a container of the CI
- **THEN** no build result is deleted
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_only_the_cache_of_the_ci_is_trimmed_also_after_a_red_part`
