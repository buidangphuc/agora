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

### Requirement: git push waits for the CI

The git hook `pre-push` SHALL look up the run of the workflow `ci` for each pushed commit in the Gitea of this machine. Without a run it SHALL push the commit there and wait. It SHALL refuse the push when the run is red, when there is none in time and when the branch is `main`. A branch that changes only documents, a commit whose subject starts with `wip`, a deleted branch and a push to the Gitea of this machine SHALL need no run. Files that are not committed SHALL NOT matter. The hook SHALL be installed without replacing a hooks path that somebody set.

#### Scenario: A push waits for the CI of its commit

- **WHEN** a commit without a run is pushed to GitHub
- **THEN** the hook pushes it to Gitea, prints the address of the run, waits, and lets the push go when it is green
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_a_push_waits_for_the_ci_of_its_commit`, `test_git_push_asks_the_hook`

#### Scenario: A commit with a result is not run again

- **WHEN** a commit that has a run is pushed
- **THEN** the hook uses that result
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_a_commit_with_a_result_is_not_run_again`

#### Scenario: A red run names the red jobs

- **WHEN** a job of the run is red
- **THEN** the push is refused and the hook names the job
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_a_red_run_refuses_the_push_and_names_the_red_jobs`

#### Scenario: No run or no result is an error

- **WHEN** Gitea starts no run of `ci`, or the run does not end in time
- **THEN** the push is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_no_run_or_no_result_is_an_error`

#### Scenario: Changes that are not committed do not matter

- **WHEN** the tree has changes that are not committed
- **THEN** the pushed commit is checked
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_changes_that_are_not_committed_do_not_matter`

#### Scenario: main is refused

- **WHEN** somebody pushes to `main`
- **THEN** the push is refused, because `main` changes only through a pull request
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_main_is_refused`

#### Scenario: Documents and backups need no run

- **WHEN** a branch changes only documents, or the subject of its commit starts with wip
- **THEN** the push passes and Gitea is not asked
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_documents_and_backups_need_no_run`

#### Scenario: A push says what nothing checks

- **WHEN** code of a unit changed without an OpenSpec change, or SQL or money changed
- **THEN** the push goes on and prints a note, for the second one with the command that runs the tests with real stores
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_a_push_says_what_nothing_checks`

#### Scenario: Only the Gitea of this machine takes an untested commit

- **WHEN** an untested commit is pushed to `ci/agora` on a loopback address, to GitHub, and to a host that only starts like a loopback address
- **THEN** only the first push passes
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_only_the_gitea_of_this_machine_takes_an_untested_commit`

#### Scenario: A rewritten branch replaces the copy in Gitea

- **WHEN** the branch was amended or rebased after its last run
- **THEN** the hook replaces the branch in Gitea and waits for the new run
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_a_rewritten_branch_replaces_the_copy_in_gitea`

#### Scenario: The login is never shown

- **WHEN** the hook runs
- **THEN** no argument and no output holds the password or the login header
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_the_login_is_never_in_the_arguments_or_the_output`

#### Scenario: The install keeps a path that somebody set

- **WHEN** the hooks are installed twice, and once while another hooks path is set
- **THEN** the second run says nothing, and the other path stays with a warning
- **VERIFIED BY**: `tools/asdlc/tests/test_push.py` `test_the_install_keeps_a_path_that_somebody_set`

### Requirement: A new worktree gets its dependencies

The git hook `post-checkout` SHALL run `tools/devenv/worktree.sh` when `git worktree add` creates a worktree beside the main checkout. The script SHALL give it the node modules, the generated code and the Python environment of the e2e, and SHALL copy node modules only from a checkout with the same lock file and Go code only from one with the same contract. A worktree elsewhere, a clone and a change of branch SHALL start nothing. A failure SHALL leave the worktree and name the command.

#### Scenario: Only a worktree beside the checkout is prepared

- **WHEN** a worktree is added beside the main checkout, another one elsewhere, and a branch is changed
- **THEN** only the first one is prepared
- **VERIFIED BY**: `tools/asdlc/tests/test_worktree.py` `test_only_a_new_worktree_beside_the_checkout_is_prepared`

#### Scenario: Generated code comes only from the same contract

- **WHEN** another checkout holds Go code of the same contract, of another one, or of an unknown one
- **THEN** it is copied in the first case and generated in the others
- **VERIFIED BY**: `tools/asdlc/tests/test_worktree.py` `test_a_worktree_never_gets_the_go_stubs_of_another_contract`

#### Scenario: A failed preparation keeps the worktree

- **WHEN** the script fails
- **THEN** the worktree exists and the message names the command to run again
- **VERIFIED BY**: `tools/asdlc/tests/test_worktree.py` `test_a_failed_preparation_keeps_the_worktree`
