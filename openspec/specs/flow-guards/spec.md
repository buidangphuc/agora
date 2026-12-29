# flow-guards Specification

## Purpose
The hooks that keep the rules of the lifecycle: a push needs a green gate, and agents are stopped before they break the flow.

## Requirements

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

### Requirement: A push needs a green CI

The git hook `pre-push` SHALL refuse a branch whose commit has no green result `ci`. `tools/ci/push.py` SHALL push the branch to the Gitea of this machine, wait for its run of the workflow `ci` and write `ci PASS` for the commit only when the run is green and the checkout did not move. A branch that changes only documents SHALL need nothing. The Gitea of this machine SHALL take an untested commit, because it runs the checks; every other remote SHALL ask for the result. `tools/asdlc/ci_local.sh` SHALL write no result. A commit whose subject starts with `wip` SHALL pass as a backup. The hook SHALL be installed without replacing a hooks path that somebody set.

#### Scenario: A push needs the CI of that commit

- **WHEN** a commit is pushed before it has the result `ci`, and again after it has
- **THEN** the first push is refused and names `tools/ci/push.py`, the second one passes, and a new commit needs the result again
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_push_needs_the_ci_of_that_commit`

#### Scenario: The last result counts

- **WHEN** the result of a commit is green, then red, then green
- **THEN** the push is refused while the last result is red
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_last_result_counts`

#### Scenario: A tree with changes proves no commit

- **WHEN** a result is written while files are not committed
- **THEN** it counts for no commit
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_tree_with_changes_proves_no_commit`

#### Scenario: The run on the Mac writes no result

- **WHEN** `ci_local.sh` runs
- **THEN** no result is written
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_mac_run_writes_no_stamp`

#### Scenario: Documents need nothing

- **WHEN** a branch changes only documents
- **THEN** the push passes without a result
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_documents_need_nothing`

#### Scenario: A wip commit is a backup

- **WHEN** the subject of the pushed commit starts with wip
- **THEN** the push passes without the gate and says so
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_wip_commit_is_a_backup`

#### Scenario: Only the Gitea of this machine takes an untested commit

- **WHEN** an untested commit is pushed to `ci/agora` on a loopback address, to GitHub, and to a host that only starts like a loopback address
- **THEN** only the first push passes
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_only_the_gitea_of_this_machine_takes_an_untested_commit`

#### Scenario: Code without a change gets a note

- **WHEN** code of a unit changed and no OpenSpec change is in the branch
- **THEN** the push passes and prints a note
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_code_without_a_change_gets_a_note`

#### Scenario: A branch can be deleted

- **WHEN** a branch is deleted on the remote
- **THEN** the push passes
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_a_branch_can_be_deleted`

#### Scenario: The install keeps a path that somebody set

- **WHEN** the hooks are installed twice, and once while another hooks path is set
- **THEN** the second run says nothing, and the other path stays with a warning
- **VERIFIED BY**: `tools/asdlc/tests/test_gate_stamp.py` `test_the_install_keeps_a_path_that_somebody_set`

#### Scenario: A green run stamps the commit and opens GitHub

- **WHEN** `push.py --github` sees a green run
- **THEN** the commit gets `ci PASS`, is pushed to GitHub, and the address of the run is printed
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_a_green_run_stamps_and_opens_github`

#### Scenario: Without the flag GitHub is left alone

- **WHEN** `push.py` runs without `--github` and the run is green
- **THEN** nothing is pushed to GitHub
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_without_the_flag_github_is_left_alone`

#### Scenario: A red run names the red jobs

- **WHEN** a job of the run is red
- **THEN** the command fails and names it, the commit gets no result and GitHub gets nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_a_red_run_writes_no_stamp_and_names_the_red_jobs`

#### Scenario: No run or no result is an error

- **WHEN** Gitea starts no run of `ci`, or the run does not end in time
- **THEN** the command fails and the commit gets no result
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_no_run_or_no_result_is_an_error`

#### Scenario: A commit made during the run is not stamped

- **WHEN** the checkout gets a new commit while the run goes
- **THEN** the command fails and writes no result
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_a_commit_made_during_the_run_is_not_stamped`

#### Scenario: main and a changed tree are refused

- **WHEN** the tree has changes, or the branch is `main`
- **THEN** the command fails and pushes nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_main_and_a_dirty_tree_are_refused`

#### Scenario: A rewritten branch replaces the copy in Gitea

- **WHEN** the branch was amended or rebased after its last run
- **THEN** the command replaces the branch in Gitea and waits for the new run
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_a_rewritten_branch_replaces_the_copy_in_gitea`

#### Scenario: The login is never shown

- **WHEN** `push.py` runs
- **THEN** no argument and no output holds the password or the login header
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_push.py` `test_the_login_is_never_in_the_arguments_or_the_output`
