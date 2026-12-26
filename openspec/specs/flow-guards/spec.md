# flow-guards Specification

## Purpose
The hooks that keep the rules of the lifecycle: a push needs a green gate, and agents are stopped before they break the flow.

## Requirements

### Requirement: A push needs a green gate

The git hook `pre-push` SHALL refuse a branch whose commit has no green result of every default job of `tools/asdlc/ci_local.sh`, or of `specs`, `features` and `repo` when only documents changed. `ci_local.sh` SHALL note each result for the commit, only from a clean tree and against `origin/main`. A commit whose subject starts with `wip` SHALL pass as a backup. The hook SHALL be installed without replacing a hooks path that somebody set.

#### Scenario: A push needs the gate on that commit

- **WHEN** a commit is pushed before the default jobs of the gate passed on it, and again after they did
- **THEN** the first push is refused and names the missing jobs, the second one passes, and a new commit needs the gate again
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_push_needs_the_gate_on_that_commit`

#### Scenario: The last result of a job counts

- **WHEN** a job is green, then red, then green on one commit
- **THEN** the push is refused while the last result is red
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_last_result_of_a_job_counts`

#### Scenario: A job that was skipped for a missing tool proves nothing

- **WHEN** a job was skipped because its tool is not installed
- **THEN** the push is refused and shows the reason of the skip
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_job_that_was_skipped_for_a_missing_tool_proves_nothing`

#### Scenario: A tree with changes proves no commit

- **WHEN** the gate runs while files are not committed
- **THEN** its results count for no commit
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_tree_with_changes_proves_no_commit`

#### Scenario: The gate notes its results

- **WHEN** a job of the gate ends
- **THEN** its result is noted for the commit
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_gate_notes_its_results`

#### Scenario: Documents need the light gate

- **WHEN** a branch changes only documents
- **THEN** the jobs specs, features and repo are enough
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_documents_need_the_light_gate`

#### Scenario: A wip commit is a backup

- **WHEN** the subject of the pushed commit starts with wip
- **THEN** the push passes without the gate and says so
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_wip_commit_is_a_backup`

#### Scenario: Code without a change gets a note

- **WHEN** code of a unit changed and no OpenSpec change is in the branch
- **THEN** the push passes and prints a note
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_code_without_a_change_gets_a_note`

#### Scenario: The install keeps a path that somebody set

- **WHEN** the hooks are installed twice, and once while another hooks path is set
- **THEN** the second run says nothing, and the other path stays with a warning
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_install_keeps_a_path_that_somebody_set`

### Requirement: Agents are stopped before they break the flow

A hook SHALL look at every shell command of an agent before it runs. It SHALL ask the owner before a merge and refuse a command that a rule of `docs/asdlc/README.md` section 2a forbids, with the reason. It SHALL judge commands, not words inside a text or a heredoc.

#### Scenario: A command against the flow is stopped

- **WHEN** an agent calls a merge, a PR that is no draft, a commit or push without hooks, or a change of an environment by kubectl
- **THEN** the merge asks the owner, the others are refused with the rule, and the same words in a text or a heredoc are not stopped
- **VERIFIED BY**: `tools/asdlc/tests/test_guard_flow.py` `test_a_command_against_the_flow_is_stopped`

#### Scenario: Nothing is pruned while the cluster is stopped

- **WHEN** an agent prunes containers or the system of Docker
- **THEN** it is refused while the node of the cluster exists and is stopped, and allowed otherwise
- **VERIFIED BY**: `tools/asdlc/tests/test_guard_flow.py` `test_nothing_is_pruned_while_the_cluster_is_stopped`

#### Scenario: A full compose run waits for the cluster to be down

- **WHEN** an agent starts the full e2e on compose
- **THEN** it is refused while the cluster runs
- **VERIFIED BY**: `tools/asdlc/tests/test_guard_flow.py` `test_a_full_compose_run_waits_for_the_cluster_to_be_down`

#### Scenario: The incident triager only reads

- **WHEN** the agent incident-triager calls a changing command
- **THEN** it is refused; other agents are not stopped by this rule
- **VERIFIED BY**: `tools/asdlc/tests/test_guard_flow.py` `test_the_incident_triager_only_reads`

#### Scenario: The hooks are wired

- **WHEN** the settings of the repository are read
- **THEN** the guard runs before every shell command of an agent, and a session switches the git hooks on
- **VERIFIED BY**: `tools/asdlc/tests/test_guard_flow.py` `test_the_hooks_are_wired`
