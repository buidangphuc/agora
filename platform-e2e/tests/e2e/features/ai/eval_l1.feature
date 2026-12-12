@ai @eval @eval_l1
Feature: Assistant L1 runs are recorded in team-eval only for the L1 service principal (change eval-l1-synthetic)
  The L1 suite of team-ai posts its per-feature summary to team-eval over internal gRPC as service-team-ai
  with scope eval.run. Any other caller is refused and the stored history stays unchanged.

  Scenario: l1_run_recorded - the L1 suite stores one run with the printed per-feature counters
    Given the eval run history is empty
    When the L1 suite runs in team-ai with a fresh commit and suite name against team-eval
    Then the L1 run exits with code 0 or 1
    And team-eval stores exactly one run for that commit and suite
    And the stored run has one row for each of the 5 assistant features
    And every stored row holds the passed and scored counters printed by the run

  Scenario Outline: l1_non_eval_run_principal_rejected - <caller> cannot record a run
    Given the eval run history is empty
    When "<caller>" records an L1 run through RecordEvalRun
    Then the L1 record call fails with PERMISSION_DENIED
    And the eval run history is still empty

    Examples:
      | caller             |
      | buyer              |
      | admin              |
      | service-eval-synth |
      | service-team-order |
