@eval_dashboards @overlay_eval_dashboards @observability @admin
Feature: LLM eval dashboards in Grafana
  The "LLM eval" Grafana folder is provisioned as code over the read-only eval_dash views and Prometheus guard
  metrics. Panel queries are run through POST /api/ds/query as admin against fixtures; fixtures replace the
  eval_dash views for the scenario and are restored afterwards, so every scenario that seeds runs in the serial lane.

  @destructive
  Scenario: A fresh stack loads every dashboard
    Given grafana runs on empty storage
    When 30 seconds have passed after grafana health answers 200
    Then the LLM eval folder lists exactly the six dashboards l1-pass-rate, judge-pass-rate, judge-human-alignment, labeler-reliability, inline-guard and ab-arms
    And the grafana log has no error line that mentions provisioning
    When grafana restarts on the same storage
    Then the LLM eval folder holds exactly six dashboards with distinct uids and titles
    When the eval-db datasource health is requested
    Then grafana answers 200 with status OK

  Scenario: A dashboard cannot be saved from the UI
    Given an admin reads the dashboard "inline-guard"
    When the admin saves it with overwrite
    Then grafana answers 400 with a message that the dashboard is provisioned

  @destructive
  Scenario: An empty window shows no data
    Given eval_dash.l1_pass_rate holds no run in the window
    When every panel of dashboard "l1-pass-rate" is queried
    Then every result is empty

  @destructive
  Scenario: A judge without human labels is not drawn as zero
    Given eval_dash.judge_human_agreement holds fail_precision 0.8, fail_recall 0.6 and n_traces 50 for judge "relevance"
    And eval_dash.judge_human_agreement holds no row for judge "groundedness"
    When the panel "precision" of dashboard "judge-human-alignment" is queried
    And the panel "recall" of dashboard "judge-human-alignment" is also queried
    Then the precision result has series "relevance" and no series named "groundedness"
    And the recall result has series "relevance" and no series named "groundedness"

  @destructive
  Scenario: No guarded replies in the window
    Given the guard fixture reports no decision
    When the panel "fail" of dashboard "inline-guard" is queried over the last 6 hours
    Then the result is empty
    And the query raised no error

  @destructive
  Scenario: An arm with 0 replies
    Given eval_dash.ab_arm_metrics holds arm "candidate" with 0 replies today and arm "control" with 100 replies today
    When the panel "Card click rate" of dashboard "ab-arms" is queried
    Then the result has the series "control" and no series named "candidate"

  Scenario: The datasource passes its health check
    When the eval-db datasource health is requested
    Then grafana answers 200 with status OK

  @destructive
  Scenario: A wrong password fails only the datasource
    Given grafana is recreated with GRAFANA_EVAL_DB_PASSWORD "wrong"
    Then grafana health answers 200

  @destructive
  Scenario: A missing eval_db affects only its panels
    Given the database eval_db is renamed away
    When grafana is recreated with the default environment
    Then grafana health answers 200

  @destructive
  Scenario: Prometheus dashboards load without eval_db
    Given the database eval_db is renamed away
    When grafana is recreated with the default environment
    And the dashboard "inline-guard" is requested as admin
    Then grafana answers 200

  Scenario: An anonymous request is refused
    When GET /api/search is called without credentials
    Then grafana answers 401
    When POST /api/user/signup is called with a new email
    Then grafana answers 401 or 403
    And no grafana user exists for that email
    When POST /api/ds/query on eval-db for eval_dash.labeler_reliability is called without credentials
    Then grafana answers 401

  @destructive @eval_dashboards_ui
  Scenario: Guard p95 over budget turns red
    Given the guard fixture reports a guard p95 of 0.9 seconds for hold feature "price"
    When an admin opens the dashboard "inline-guard" in the browser
    Then the guard budget panel draws the series "price" in red

  @destructive @eval_dashboards_ui
  Scenario: A flag feature is not compared with the budget
    Given the guard fixture reports a guard p95 of 0.3 seconds for hold feature "price"
    And the guard fixture reports a guard p95 of 0.3 seconds for flag feature "general"
    When an admin opens the dashboard "inline-guard" in the browser
    Then the guard budget panel lists the series "price" and no series named "general"

  @destructive @eval_dashboards_ui
  Scenario: A labeller below threshold is highlighted
    Given eval_dash.labeler_reliability holds pseudonym "lbl-0000" with gold_accuracy 0.4, self_consistency 0.5, kappa 0.1 and weight 0
    When an admin opens the dashboard "labeler-reliability" in the browser
    Then the table row for "lbl-0000" is coloured red

  @destructive @eval_dashboards_ui
  Scenario: A guardrail breach is visible next to a business gain
    Given arm "candidate" has a p95 latency of 130 ms against 100 ms for "control" today
    And arm "candidate" has a card_click_rate of 0.30 against 0.20 for "control" today
    When an admin opens the dashboard "ab-arms" in the browser
    Then the "P95 latency" panel shows a red breach point beside the series "candidate"
    And the "Card click rate" panel does not draw the series "candidate" in red

  @destructive @eval_dashboards_ui
  Scenario: A judge with too few traces is marked
    Given eval_dash.judge_human_agreement holds fail_precision 0.8, fail_recall 0.6 and n_traces 5 for judge "groundedness"
    When an admin opens the dashboard "judge-human-alignment" in the browser
    Then the table row for "groundedness" is marked "low sample"

  @destructive @eval_dashboards_ui
  Scenario: Arm colours are shared
    Given eval_dash.ab_arm_metrics holds arms "control" and "candidate" with 100 replies each today
    When an admin opens the dashboard "ab-arms" in the browser
    Then each arm has the same colour in all five panels
