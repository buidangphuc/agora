## REMOVED Requirements

### Requirement: The e2e stack runs one standing overlay

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "Every compose environment runs one standing overlay".

## ADDED Requirements

### Requirement: Every compose environment runs one standing overlay

`e2e/compose/standing.yaml` SHALL hold the settings the whole e2e suite needs, and `agora_env.py` SHALL apply it to every compose environment. An overlay of one scenario group SHALL NOT repeat a standing value.

#### Scenario: Every environment uses the standing overlay

- **WHEN** `agora_env.py` picks the overlays of a new environment
- **THEN** it picks `standing.yaml`, and the test fails when another overlay repeats a value of that file
- **VERIFIED BY**: `tools/asdlc/tests/test_agora_env.py` `test_every_env_runs_the_standing_overlay`; `tools/asdlc/tests/test_compose_lint.py` `test_no_scenario_overlay_repeats_the_standing_settings`
