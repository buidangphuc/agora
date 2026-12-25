## ADDED Requirements

### Requirement: Contracts are compared before a context moves alone

`tools/devenv/compat.py` SHALL compare, for contexts that move to given commits, each direct call between a moved context and a context that runs in the
environment. The calls and services of a context SHALL be those of `units.yaml` at the commit of that context, not of the checkout. It SHALL refuse the pair when a `.proto` file of a package that the provider serves, or of `platform/common`, differs between the two commits, and SHALL name the context to add.
It SHALL NOT add a context by itself. Comments, spaces and line breaks SHALL NOT count as a difference.

#### Scenario: A caller before its provider is refused

- **WHEN** a context moves to a commit with other contracts of a unit it calls, and the context of that unit stays
- **THEN** the pair is refused, and the message names caller, provider, package, both commits and the context to add
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_caller_before_its_provider_is_refused_and_the_provider_is_named`

#### Scenario: A provider before its caller is refused

- **WHEN** a context moves to a commit with other contracts of its own, and its callers stay
- **THEN** each calling context is named, and the gateway counts as a caller
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_provider_before_its_caller_is_refused_and_the_caller_is_named`

#### Scenario: Equal contracts pass

- **WHEN** only code or tests differ between the two commits
- **THEN** nothing is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_equal_contracts_are_accepted`

#### Scenario: A change that the moved context does not use passes

- **WHEN** the contracts of a unit differ that the moved context neither is nor calls
- **THEN** nothing is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_change_that_no_moved_context_uses_passes`

#### Scenario: A changed comment is no difference

- **WHEN** two commits differ in the comments, spaces or line breaks of a `.proto` file, and then in a number or a text value of it
- **THEN** the first pair passes and the second is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_changed_comment_is_no_other_contract`

#### Scenario: A group passes at one commit only

- **WHEN** a caller and its provider move together
- **THEN** they pass at the same commit, and with different contracts at two commits the message asks for one commit
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_contexts_that_move_together_pass_at_one_commit_only`

#### Scenario: What does not run is no partner

- **WHEN** a called context, or one service of it, does not run in the environment
- **THEN** it is not compared
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_what_does_not_run_in_the_environment_is_no_partner`

#### Scenario: A change of the common messages counts for every provider

- **WHEN** `platform/common` differs between the two commits
- **THEN** each pair with a provider of a contract package is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_change_of_the_common_messages_counts_for_every_provider`

#### Scenario: Every package of a provider counts

- **WHEN** a unit serves two packages and only the second one differs
- **THEN** the pair is refused and the package is named
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_every_package_of_a_provider_counts`

#### Scenario: A missing commit is an error

- **WHEN** a commit of a moved or a running context is not in the checkout
- **THEN** the check fails and names the commit and the context
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_missing_commit_is_an_error`

#### Scenario: An unknown context is an error

- **WHEN** a name is no context of `units.yaml` at its commit
- **THEN** the check fails and names it
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_an_unknown_context_is_an_error`

#### Scenario: The calls of the moved versions count

- **WHEN** the checkout no longer has a call, or the contracts of its provider, but the version of the caller still makes it
- **THEN** the pair is refused, and a caller at a commit without the call is not compared
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_the_calls_of_the_moved_versions_count`

#### Scenario: Contexts have the names of the release files

- **WHEN** the names of the check are compared with the releases of `deploy.py`
- **THEN** they are equal
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_contexts_have_the_names_of_the_release_files`

#### Scenario: Every package has a known provider

- **WHEN** the packages of the contracts are compared with the services that the code registers
- **THEN** each package except `common` and `events` has exactly the providers that serve it, and a new package without one fails the test
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_every_package_has_the_providers_that_serve_it`
