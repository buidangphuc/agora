## MODIFIED Requirements

### Requirement: The e2e stack runs one standing overlay

`e2e/compose/standing.yaml` SHALL hold the settings the whole e2e suite needs, and `agora_env.py` SHALL apply it to every compose environment. A Kubernetes preview SHALL use `e2e/compose/preview.yaml` instead, which SHALL NOT set a value that names a service the preview does not deploy. An overlay of one scenario group SHALL NOT repeat a standing value.

#### Scenario: Every environment uses the standing overlay

- **WHEN** `agora_env.py` picks the overlays of a new environment
- **THEN** it picks `standing.yaml`, and the test fails when another overlay repeats a value of that file
- **VERIFIED BY**: `tools/asdlc/tests/test_agora_env.py` `test_every_env_runs_the_standing_overlay`; `tools/asdlc/tests/test_compose_lint.py` `test_no_scenario_overlay_repeats_the_standing_settings`

#### Scenario: A preview does not depend on the fakes

- **WHEN** `agora_env.py preview up` writes the chart values
- **THEN** ai keeps the mock chat backend, the short timers are set, and the test fails when an overlay value names a service that is not deployed
- **VERIFIED BY**: `tools/asdlc/tests/test_agora_env.py` `test_a_preview_gets_no_setting_that_needs_a_service_it_does_not_deploy`
