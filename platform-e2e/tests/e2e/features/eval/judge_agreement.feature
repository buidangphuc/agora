@eval @eval_judges
Feature: Judge verdicts are compared with the weighted human consensus

  Scenario: EJ-01 Precision and recall are computed (Precision and recall of fail)
    Given traces judged by "relevance" with human verdicts are snapshotted:
      | judge | human | count |
      | fail  | fail  | 8     |
      | fail  | pass  | 2     |
      | pass  | fail  | 4     |
      | pass  | pass  | 4     |
    And "admin-root" creates batch "b1" with size=18 audience=SYNTHETIC
    And "labeler-1" labels every task with the intended human verdict
    When "admin-root" requests the agreement of judge "relevance" for the seeded day
    Then the agreement row has precision_fail 0.8 and recall_fail 0.667 with compared 18

  Scenario: EJ-04 Judges are reported separately (Judges are reported separately)
    Given traces judged by "relevance" and "groundedness" with human verdicts are snapshotted:
      | judge | human | count |
      | fail  | fail  | 3     |
      | pass  | pass  | 3     |
    And "admin-root" creates batch "b1" with size=6 audience=SYNTHETIC
    And "labeler-1" labels every task with the intended human verdict
    When "admin-root" requests the agreement of all judges for the seeded day
    Then the report holds exactly one row for each of the judges "relevance" and "groundedness" on the seeded day

  Scenario: EJ-05 An inverted range or unknown judge is rejected (Invalid agreement request is rejected)
    When "admin-root" requests the agreement from "2026-11-30" to "2026-11-29" for judge ""
    Then the call fails with INVALID_ARGUMENT
    When "admin-root" requests the agreement from "2026-11-01" to "2026-11-30" for judge "tone"
    Then the call fails with INVALID_ARGUMENT

  Scenario: EJ-06 A labeler cannot read agreement (Labeler cannot read agreement)
    When "labeler-1" requests the agreement from "2026-11-01" to "2026-11-30" for judge ""
    Then the call fails with PERMISSION_DENIED

  Scenario: EO-27 The agreement view ignores a weight-0 label like the API (Agreement view ignores a weight-0 label)
    Given 9 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 5 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And traces judged by "relevance" with human verdicts are snapshotted:
      | judge | human | count |
      | fail  | pass  | 1     |
    And "admin-root" creates batch "b1" with size=10 audience=SYNTHETIC features=price gold=0.5
    When "labeler-1" answers every gold task correctly except 0 in the queue
    And "labeler-2" answers every gold task wrongly and labels every other task FAIL
    Then within 90 seconds the agreement view shows judge "relevance" with fail_precision 0, fail_recall NULL and n_traces 1 on the seeded day
    And GetJudgeAgreement for judge "relevance" on the seeded day shows precision_fail 0 and compared 1
