# eval-dashboards Specification

## Purpose
An overview of the LLM eval platform in the existing Grafana: quality over time, judge and labeller trust, the
inline guard, and A/B arms, provisioned as code.

## Requirements

### Requirement: The LLM eval folder is provisioned as code

THE SYSTEM SHALL provision, from files under `infra/observability/grafana/provisioning`, a Grafana
folder "LLM eval" holding exactly the dashboards `l1-pass-rate`, `judge-pass-rate`, `judge-human-alignment`,
`labeler-reliability`, `inline-guard` and `ab-arms`. Dashboards SHALL NOT be editable from the UI and SHALL refer to
datasources only by the uids `prometheus` and `eval-db`.

#### Scenario: A fresh stack loads every dashboard
- **WHEN** the infra stack starts with empty Grafana storage and `GET /api/search?folderUIDs=<LLM eval folder>` is
  called as admin 30 s after `/api/health` answers 200
- **THEN** the response SHALL list exactly the six dashboard uids above

#### Scenario: A fresh stack logs no provisioning error
- **WHEN** the infra stack starts with empty Grafana storage and 30 s have passed after `/api/health` answers 200
- **THEN** the Grafana log SHALL contain no line with `level=error` that mentions `provisioning`

#### Scenario: A dashboard cannot be saved from the UI
- **WHEN** an admin calls `POST /api/dashboards/db` with `overwrite=true` for uid `inline-guard`
- **THEN** Grafana SHALL answer 400 with a message that the dashboard is provisioned
- **VERIFIED BY**: `infra/observability/tests/test_llm_eval_dashboards_files.py` `test_provider_blocks_ui_updates__scenario_dashboard_cannot_be_saved_from_ui`; `infra/observability/tests/test_grafana_container.py` `test_a_provisioned_dashboard_cannot_be_saved`

#### Scenario: A dashboard referring to an unknown datasource fails the gate
- **WHEN** `check_dashboards.py` runs on a dashboard JSON whose panel uses datasource uid `unknown`
- **THEN** it SHALL exit 1 and print the dashboard uid and the panel title
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_unknown_datasource_fails_gate__scenario_unknown_datasource`

#### Scenario: A malformed dashboard file fails the gate
- **WHEN** `check_dashboards.py` runs on a dashboard file with invalid JSON, or with no uid, or with a uid already used by another file
- **THEN** it SHALL exit 1 naming the file
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_invalid_json_fails_gate_naming_file__scenario_malformed_file`

#### Scenario: Provisioning is idempotent
- **WHEN** Grafana restarts on the same storage
- **THEN** the folder SHALL hold exactly six dashboards with distinct uids and titles

### Requirement: Eval data reaches Grafana through a read-only PostgreSQL datasource

THE SYSTEM SHALL provision a PostgreSQL datasource named `EvalDB` (uid `eval-db`) on database `eval_db` using the role
`eval_ro`, with the password read from `GRAFANA_EVAL_DB_PASSWORD` and no password in the repository. Panels SHALL
query only views of schema `eval_dash`. The role SHALL have no write privilege and no access to base tables.

#### Scenario: The datasource passes its health check
- **WHEN** `GET /api/datasources/uid/eval-db/health` is called on a stack where `eval` has migrated `eval_db`
- **THEN** Grafana SHALL answer 200 with status OK
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_evaldb_health_check_reports_a_wrong_password`; `e2e/tests/e2e/features/ops/eval_dashboards.feature` `A fresh stack loads every dashboard`

#### Scenario: A write through the datasource is rejected
- **WHEN** a SQL query `INSERT INTO eval_dash.l1_pass_rate DEFAULT VALUES` is run through `POST /api/ds/query` on `eval-db`
- **THEN** the query SHALL fail with a permission or read-only error
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestReadOnlyRoleCannotWrite_EO19`

#### Scenario: A base table cannot be read
- **WHEN** a SQL query `SELECT * FROM public.eval_labels LIMIT 1` is run through `POST /api/ds/query` on `eval-db`
- **THEN** the query SHALL fail with a permission denied error
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestReadOnlyRoleHasNoBaseTablePrivilege_EO07`

#### Scenario: A panel query reads views only
- **WHEN** `check_dashboards.py` scans every Postgres target
- **THEN** it SHALL exit 1 for any query that names a relation outside schema `eval_dash`, or that lacks a `$__timeFilter`
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_relation_outside_eval_dash_fails_gate__scenario_views_only`

#### Scenario: A missing eval_db affects only its panels
- **WHEN** Grafana starts while `eval_db` does not exist
- **THEN** Grafana SHALL answer 200 on `/api/health`
- **VERIFIED BY**: `infra/observability/tests/test_grafana_compose_env.py` `test_scenario_missing_eval_db_affects_only_its_panels_no_new_depends_on`; `infra/observability/tests/test_grafana_container.py` `test_grafana_is_healthy_without_eval_db`

#### Scenario: Prometheus dashboards load without eval_db
- **WHEN** `eval_db` does not exist and `GET /api/dashboards/uid/inline-guard` is called
- **THEN** Grafana SHALL answer 200
- **VERIFIED BY**: `infra/observability/tests/test_inline_guard_file.py` `test_reads_prometheus_only__scenario_outcome_rates`; `infra/observability/tests/test_grafana_container.py` `test_inline_guard_loads_without_eval_db`

### Requirement: Dashboards respect the time-range and refresh limits

Every dashboard SHALL default to the range `now-30d` (Postgres dashboards) or `now-6h` (`inline-guard`) and SHALL refresh
no faster than once a minute.

#### Scenario: Default ranges are set
- **WHEN** `check_dashboards.py` scans the six dashboards
- **THEN** it SHALL exit 1 unless `time.from` is `now-6h` for `inline-guard` and `now-30d` for the other five
- **VERIFIED BY**: `infra/observability/tests/test_inline_guard_file.py::test_default_range_is_six_hours__scenario_default_ranges_are_set`

#### Scenario: Refresh is at least one minute
- **WHEN** `check_dashboards.py` scans a dashboard whose `refresh` is `30s`
- **THEN** it SHALL exit 1 naming the dashboard uid
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_refresh_below_one_minute_fails_gate__scenario_refresh`

#### Scenario: A wrong default range fails the gate
- **WHEN** `check_dashboards.py` scans `inline-guard` whose `time.from` is `now-30d`
- **THEN** it SHALL exit 1 naming the dashboard uid
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_inline_guard_wrong_range_fails_gate__scenario_default_ranges`

### Requirement: L1 and judge quality is shown over time

The dashboards `l1-pass-rate` and `judge-pass-rate` SHALL show the Level 1 pass rate per feature, and the judge pass rate per
criterion, as a time series with the pass count and the total in the tooltip. A window with no runs SHALL show "No data".
Time filters use `$__timeFilter(ts)`.

#### Scenario: L1 pass rate per feature
- **WHEN** `eval_dash.l1_pass_rate` holds two runs for feature `price` with 9 of 10 and 10 of 10 passed in the window
- **THEN** the panel query on `l1-pass-rate` SHALL return two points for `price` with values 0.9 and 1.0
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_l1_pass_rate_is_one_point_per_feature_and_day`

#### Scenario: The L1 tooltip shows passed and total
- **WHEN** `eval_dash.l1_pass_rate` holds 9 passed of 10 for feature `price` and the panel query is run through `POST /api/ds/query`
- **THEN** the result frame SHALL carry the fields `passed` = 9 and `total` = 10 next to the rate
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_l1_pass_rate_is_one_point_per_feature_and_day`

#### Scenario: The L1 tooltip lists passed and total
- **WHEN** `check_dashboards.py` scans `l1-pass-rate`
- **THEN** it SHALL exit 1 unless the panel tooltip configuration lists the fields `passed` and `total`
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_l1_tooltip_without_passed_and_total_fails_gate__scenario_l1_tooltip_lists_fields`

#### Scenario: Judge pass rate per criterion
- **WHEN** `eval_dash.judge_pass_rate` holds 3 passed of 4 for judge `groundedness` and criterion `grounding`
- **THEN** the panel on `judge-pass-rate` SHALL show 0.75 for series `grounding`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_judge_pass_rate_is_a_series_per_criterion`

#### Scenario: An empty window shows no data
- **WHEN** the selected range contains no L1 run
- **THEN** every panel on `l1-pass-rate` SHALL render "No data"
- **VERIFIED BY**: `infra/observability/tests/test_llm_eval_dashboards_files.py` `test_empty_window_is_not_filled_with_zero__scenario_empty_window_shows_no_data`; `infra/observability/tests/test_dashboard_queries.py` `test_an_empty_window_returns_no_row`

### Requirement: Judge-human alignment is shown as precision and recall of fail

The dashboard `judge-human-alignment` SHALL show, per judge over time, the precision and the recall of the verdict
"fail" against reliability-weighted human labels, with the number of compared traces. The weighting is computed by the view
`eval_dash.judge_human_agreement`; the dashboard shows its columns unchanged. It SHALL NOT show raw agreement. The
low-sample threshold is the dashboard constant 20 compared traces.

#### Scenario: Precision and recall per judge
- **WHEN** `eval_dash.judge_human_agreement` holds fail_precision 0.8, fail_recall 0.6 and n_traces 50 for judge `groundedness`
- **THEN** the precision and recall panels SHALL show 0.8 and 0.6 for series `groundedness`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_judge_alignment_panels_show_precision_recall_and_trace_count`

#### Scenario: Compared trace count is shown
- **WHEN** `eval_dash.judge_human_agreement` holds n_traces 50 for judge `groundedness`
- **THEN** the table SHALL show 50 in the n_traces column
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_judge_alignment_panels_show_precision_recall_and_trace_count`

#### Scenario: A judge without human labels is not drawn as zero
- **WHEN** a judge has no row in `eval_dash.judge_human_agreement` in the window
- **THEN** its precision and recall series SHALL be absent, not 0
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_judge_alignment_panels_show_precision_recall_and_trace_count`; `infra/observability/tests/test_judge_human_alignment_file.py` `test_no_series_is_filled_with_zero__scenario_judge_without_human_labels_is_not_drawn_as_zero`

#### Scenario: A judge with too few traces is marked
- **WHEN** a judge has n_traces below the dashboard constant 20 in the window
- **THEN** the table SHALL mark that row "low sample"
- **VERIFIED BY**: `infra/observability/tests/test_judge_human_alignment_file.py` `test_low_sample_mark_uses_constant_twenty__scenario_judge_with_too_few_traces_is_marked`; `infra/observability/tests/test_dashboard_queries.py` `test_a_judge_with_few_traces_is_marked_low_sample`

### Requirement: Labeller reliability is shown by pseudonym only

The dashboard `labeler-reliability` SHALL show, per labeller, gold accuracy, self-consistency, Cohen's kappa, the number of
labels and the label weight, identified by `labeler_pseudonym`. It SHALL NOT show or query an internal labeller id, an
account name, an email, a label, a critique or a trace id.

#### Scenario: Reliability table
- **WHEN** `eval_dash.labeler_reliability` holds pseudonym `lbl-7f3a` with gold_accuracy 0.95, self_consistency 0.9, kappa 0.71 and weight 1
- **THEN** the table SHALL show one row for `lbl-7f3a` with those four values
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_labeler_reliability_table_has_the_latest_row_per_pseudonym`

#### Scenario: A labeller below threshold is highlighted
- **WHEN** a labeller has weight 0
- **THEN** its table row SHALL be coloured red
- **VERIFIED BY**: `infra/observability/tests/test_labeler_reliability_file.py` `test_weight_zero_row_is_red__scenario_labeller_below_threshold_is_highlighted`; `infra/observability/tests/test_labeler_reliability_file.py` `test_weight_zero_row_is_solid_red__scenario_labeller_below_threshold_is_highlighted`; `infra/observability/tests/test_dashboard_queries.py` `test_labeler_reliability_table_has_the_latest_row_per_pseudonym`

#### Scenario: Identity columns are absent from every query
- **WHEN** `check_dashboards.py` scans `labeler-reliability`
- **THEN** it SHALL exit 1 if a query or a column mapping names `labeler_id`, `user_id`, `email` or `trace_id`
- **VERIFIED BY**: `infra/observability/tests/test_check_dashboards.py::test_identity_column_in_query_fails_gate__scenario_identity_columns`

#### Scenario: An unauthenticated query is refused
- **WHEN** `POST /api/ds/query` on `eval-db` for `eval_dash.labeler_reliability` is called without credentials
- **THEN** Grafana SHALL answer 401
- **VERIFIED BY**: `infra/observability/tests/test_grafana_compose_env.py` `test_scenario_anonymous_request_is_refused_anonymous_disabled`; `infra/observability/tests/test_grafana_container.py` `test_anonymous_requests_and_sign_up_are_refused`

#### Scenario: The datasource cannot reveal the internal id
- **WHEN** a SQL query `SELECT labeler_id FROM eval_dash.labeler_reliability` is run through `POST /api/ds/query` on `eval-db`
- **THEN** the query SHALL fail with a column does not exist error
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestViewColumnsExact_EO26_EO24`

### Requirement: The inline guard is shown against its latency budget

The dashboard `inline-guard` SHALL show, per feature, the rates of outcomes `fail`, `regenerated_pass`, `safe_answer` and
`guard_error` as a share of guarded replies, and the p95 of guard latency for `hold` features against a threshold line at
800 ms. The p95 of the regeneration latency SHALL be a separate panel with no budget line.

#### Scenario: Outcome rates
- **WHEN** `eval_guard_decisions_total` rose by 100 for feature `price` in 5 minutes, of which 6 with outcome `fail`
- **THEN** the `fail` rate panel SHALL show 0.06 for series `price`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_guard_outcome_panels_rate_each_feature_in_every_mode`

#### Scenario: Guard p95 over budget turns red
- **WHEN** the p95 of `eval_guard_duration_seconds` for a `hold` feature is 0.9 s
- **THEN** the panel SHALL draw the 0.8 s threshold line and colour that series red
- **VERIFIED BY**: `infra/observability/tests/test_inline_guard_file.py` `test_budget_panel_p95_hold_only_with_red_threshold__scenario_guard_p95_over_budget_turns_red`; `infra/observability/tests/test_dashboard_queries.py` `test_guard_p95_panel_rates_hold_features_only`

#### Scenario: A flag feature is not compared with the budget
- **WHEN** a feature has mode `flag`
- **THEN** it SHALL NOT appear in the budget panel
- **VERIFIED BY**: `infra/observability/tests/test_inline_guard_file.py` `test_flag_feature_is_not_in_budget_panel__scenario_flag_feature_is_not_compared_with_the_budget`; `infra/observability/tests/test_dashboard_queries.py` `test_guard_p95_panel_rates_hold_features_only`

#### Scenario: A flag feature appears in the outcome panels
- **WHEN** `eval_guard_decisions_total{feature="general",mode="flag"}` rose by 50 in 5 minutes, of which 5 with outcome `fail` and 1 with outcome `guard_error`
- **THEN** the `fail` rate panel SHALL show 0.1 for series `general`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_guard_outcome_panels_rate_each_feature_in_every_mode`

#### Scenario: A flag feature has no safe_answer series
- **WHEN** `eval_guard_decisions_total{feature="general",mode="flag"}` has no sample with outcome `safe_answer`
- **THEN** the `safe_answer` rate panel SHALL show no series named `general`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_guard_outcome_panels_rate_each_feature_in_every_mode`

#### Scenario: No guarded replies in the window
- **WHEN** no decision was recorded in the window
- **THEN** the rate panels SHALL render "No data" and not divide by zero
- **VERIFIED BY**: `infra/observability/tests/test_inline_guard_file.py` `test_empty_window_is_no_data__scenario_no_guarded_replies_in_the_window`; `infra/observability/tests/test_dashboard_queries.py` `test_guard_panels_are_empty_without_decisions`

### Requirement: A/B arms show business metrics beside guardrails

The dashboard `ab-arms` SHALL have the panels "Card click rate", "Add-to-cart rate", "Error rate", "P95 latency" and
"Token cost", reading the columns `card_click_rate`, `add_to_cart_rate`, `error_rate`, `p95_latency_ms` and `token_cost`
of `eval_dash.ab_arm_metrics` (columns `arm`, `day`, `replies`, ...), filtered with `$__timeFilter(day)`, with the same
arm legend and colours in every panel. Arm names SHALL come from the data, not from the dashboard file. The "P95 latency"
query SHALL compute a SQL column `breach`: 1 when the arm is not `control` and its p95_latency_ms is more than 20 %
(relative) above the `control` p95_latency_ms of the same day, else 0. The panel SHALL draw `breach` as red points on a
hidden 0-1 axis (transparent at 0, red at 1, not in the legend), so each breaching arm-day is marked red next to the
arm's p95 line; the p95 lines keep their arm colours. The `breach` field is not an arm series. An
arm-day whose p95_latency_ms or token_cost is NULL SHALL have no point in that panel, and a panel without any point SHALL show
"No data".

#### Scenario: Guardrails per arm come from the same view
- **WHEN** `check_dashboards.py` scans `ab-arms`
- **THEN** it SHALL exit 1 if any target of that dashboard uses datasource `prometheus`
- **VERIFIED BY**: `infra/observability/tests/test_ab_arms_file.py::test_every_panel_reads_its_column_from_the_view__scenario_guardrails_per_arm_come_from_the_same_view`

#### Scenario: Two arms side by side
- **WHEN** `eval_dash.ab_arm_metrics` holds arms `control` and `candidate` in the window
- **THEN** every panel on `ab-arms` SHALL show exactly those two arm series, not counting the `breach` field of "P95 latency"
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_ab_panels_show_exactly_the_arms_in_the_data`

#### Scenario: Arm colours are shared
- **WHEN** `eval_dash.ab_arm_metrics` holds arms `control` and `candidate` in the window
- **THEN** each arm SHALL have the same colour in every panel on `ab-arms`
- **VERIFIED BY**: `infra/observability/tests/test_ab_arms_file.py` `test_arm_colours_are_shared_by_name__scenario_arm_colours_are_shared`; `infra/observability/tests/test_ab_arms_file.py` `test_p95_series_is_named_by_the_arm_alone__scenario_arm_colours_are_shared`; `infra/observability/tests/test_dashboard_queries.py` `test_ab_panels_show_exactly_the_arms_in_the_data`

#### Scenario: An arm missing from the data is not invented
- **WHEN** `eval_dash.ab_arm_metrics` holds no row for arm `candidate` in the window
- **THEN** no panel on `ab-arms` SHALL show a series named `candidate`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_ab_panels_show_exactly_the_arms_in_the_data`

#### Scenario: A guardrail breach is visible next to a business gain
- **WHEN** arm `candidate` has a higher card_click_rate and a p95 latency of 130 ms against 100 ms for `control` on the same day
- **THEN** the "P95 latency" panel SHALL show a red breach point for `candidate` on that day
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_p95_panel_flags_an_arm_more_than_a_fifth_slower_than_control`; `infra/observability/tests/test_ab_arms_file.py` `test_breach_override_colours_red__scenario_guardrail_breach_is_visible_next_to_business_gain`; `infra/observability/tests/test_dashboard_queries.py` `test_card_click_gain_is_shown_beside_a_latency_breach`; `infra/observability/tests/test_ab_arms_file.py` `test_only_latency_has_breach_rule__scenario_breach_column_is_computed_in_sql`

#### Scenario: The breach column is computed in SQL
- **WHEN** arm `candidate` has a p95 latency of 130 ms against 100 ms for `control` on the same day and the "P95 latency" query is run through `POST /api/ds/query`
- **THEN** the result SHALL hold `breach` = 1 for `candidate`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_p95_panel_flags_an_arm_more_than_a_fifth_slower_than_control`

#### Scenario: A business gain stays visible beside a breach
- **WHEN** arm `candidate` has a higher card_click_rate and a p95 latency of 130 ms against 100 ms for `control` on the same day
- **THEN** the "Card click rate" panel SHALL show the higher value for `candidate`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_card_click_gain_is_shown_beside_a_latency_breach`

#### Scenario: A small latency gap is not a breach
- **WHEN** arm `candidate` has a p95 latency of 115 ms against 100 ms for `control` on the same day
- **THEN** the "P95 latency" query SHALL return `breach` = 0 for `candidate`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_p95_panel_flags_an_arm_more_than_a_fifth_slower_than_control`

#### Scenario: An arm with 0 replies
- **WHEN** an arm has 0 replies in the window
- **THEN** its rate panels SHALL show "No data" for that arm
- **VERIFIED BY**: `infra/observability/tests/test_ab_arms_file.py` `test_rate_panels_skip_arms_with_zero_replies__scenario_an_arm_with_0_replies`; `infra/observability/tests/test_dashboard_queries.py` `test_an_arm_with_zero_replies_has_no_rate`

#### Scenario: An unmeasured figure is no data
- **WHEN** arm `candidate` has NULL p95_latency_ms or NULL token_cost for a day and `control` has both
- **THEN** the "P95 latency" or "Token cost" query SHALL return no row for `candidate` on that day
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_an_unmeasured_figure_is_no_data_and_not_zero`

### Requirement: The Grafana container receives the datasource password

The `grafana` service in `infra/compose/infra.yaml` SHALL receive `GRAFANA_EVAL_DB_PASSWORD` from the
environment with a local default, and SHALL NOT wait on `eval_db`. The role `eval_ro` and the `eval_dash` views are
provided by `eval-labeling-service`.

#### Scenario: The password reaches the datasource
- **WHEN** the stack starts with `GRAFANA_EVAL_DB_PASSWORD` unset and `eval_ro` migrated with its local default password
- **THEN** `GET /api/datasources/uid/eval-db/health` SHALL answer 200 with status OK

#### Scenario: A wrong password fails only the datasource
- **WHEN** the stack starts with `GRAFANA_EVAL_DB_PASSWORD=wrong`
- **THEN** `/api/health` SHALL answer 200
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_evaldb_health_check_reports_a_wrong_password`; `infra/observability/tests/test_grafana_compose_env.py` `test_scenario_wrong_password_fails_only_the_datasource_value_is_forwarded_verbatim`

#### Scenario: A wrong password is reported by the datasource health check
- **WHEN** the stack runs with `GRAFANA_EVAL_DB_PASSWORD=wrong` and `GET /api/datasources/uid/eval-db/health` is called
- **THEN** the response SHALL report an authentication error
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_evaldb_health_check_reports_a_wrong_password`

#### Scenario: Datasource limits are set
- **WHEN** `check_dashboards.py` scans `datasources.yml`
- **THEN** it SHALL exit 1 unless the `eval-db` entry has `jsonData.maxOpenConns` 5 and `jsonData.timeout` 10
- **VERIFIED BY**: `infra/observability/tests/test_datasources_file.py::test_evaldb_limits_are_set__scenario_datasource_limits`

#### Scenario: The password is not in the repository
- **WHEN** `check_dashboards.py` scans `datasources.yml`
- **THEN** it SHALL exit 1 if the `eval-db` entry holds a literal password instead of `$__env{GRAFANA_EVAL_DB_PASSWORD}`
- **VERIFIED BY**: `infra/observability/tests/test_datasources_file.py::test_evaldb_password_comes_from_env_not_repository__scenario_password_not_in_repo`

### Requirement: Viewing the folder needs a Grafana login

THE SYSTEM SHALL keep Grafana sign-up and anonymous access off, so the folder and its datasources are reachable
only with a Grafana account.

#### Scenario: An anonymous request is refused
- **GIVEN** the grafana service environment sets `GF_AUTH_ANONYMOUS_ENABLED=false` and `GF_USERS_ALLOW_SIGN_UP=false`
- **WHEN** `GET /api/search` is called without credentials
- **THEN** Grafana SHALL answer 401
- **VERIFIED BY**: `infra/observability/tests/test_grafana_compose_env.py` `test_scenario_anonymous_request_is_refused_anonymous_disabled`; `infra/observability/tests/test_grafana_container.py` `test_anonymous_requests_and_sign_up_are_refused`

#### Scenario: Sign-up is disabled
- **WHEN** `POST /api/user/signup` is called with a new email
- **THEN** Grafana SHALL answer 401 or 403 and create no user
- **VERIFIED BY**: `infra/observability/tests/test_grafana_compose_env.py` `test_scenario_sign_up_is_disabled`; `infra/observability/tests/test_grafana_container.py` `test_anonymous_requests_and_sign_up_are_refused`
