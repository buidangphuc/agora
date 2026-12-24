## ADDED Requirements

### Requirement: The smoke run uses the kind cluster of this machine

`make -C infra/cluster smoke` and `smoke-staging` SHALL run the `@smoke` scenarios through `infra/cluster/smoke.sh`. The script
SHALL name the kube context `kind-marketplace` in every cluster call and SHALL refuse to run when that context is missing or its
API server is not on loopback. For the length of the run it SHALL forward `qdrant` and `valkey` to free loopback ports, and the
gateway of the environment to `localhost:8080`, the address the buyer image sends its tracking to. It SHALL refuse to run when
that port is in use, and SHALL close every forward when it ends. It SHALL need no admin account. The browser SHALL open the buyer
app over `https`, because the checkout needs a secure context and `staging` sets `Secure` cookies, and SHALL pause between
actions so that one user stays under the default per-user rate limit of the gateway.

#### Scenario: The smoke run forwards its stores and closes them

- **WHEN** the smoke script runs for `local`, then for `staging`
- **THEN** the suite gets the `https` address of the buyer app and the addresses of the forwarded `qdrant` and `valkey`, the gateway of that environment is on port 8080, the browser pauses 500 ms between actions, and no forward is left after the run
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_the_stores_and_the_gateway_are_forwarded_for_the_run_only`

#### Scenario: The smoke run refuses another cluster

- **WHEN** the context `kind-marketplace` is missing, or its API server is not on this machine
- **THEN** the script exits non-zero, opens no forward and starts no scenario
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_another_cluster_is_refused`

#### Scenario: The smoke run refuses a busy tracking port

- **WHEN** something already listens on `localhost:8080`
- **THEN** the script exits non-zero, names the port and starts no scenario
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_a_busy_browser_port_is_refused`

#### Scenario: A red smoke scenario fails the smoke run

- **WHEN** a scenario of the suite fails
- **THEN** the script exits non-zero and no forward is left
- **VERIFIED BY**: `infra/gitops/tests/test_cluster_smoke.py` `test_a_red_suite_fails_the_target_and_closes_the_forwards`
