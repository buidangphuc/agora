## MODIFIED Requirements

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

#### Scenario: An arm missing from the data is not invented
- **WHEN** `eval_dash.ab_arm_metrics` holds no row for arm `candidate` in the window
- **THEN** no panel on `ab-arms` SHALL show a series named `candidate`
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_ab_panels_show_exactly_the_arms_in_the_data`

#### Scenario: A guardrail breach is visible next to a business gain
- **WHEN** arm `candidate` has a higher card_click_rate and a p95 latency of 130 ms against 100 ms for `control` on the same day
- **THEN** the "P95 latency" panel SHALL show a red breach point for `candidate` on that day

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

#### Scenario: An unmeasured figure is no data
- **WHEN** arm `candidate` has NULL p95_latency_ms or NULL token_cost for a day and `control` has both
- **THEN** the "P95 latency" or "Token cost" query SHALL return no row for `candidate` on that day
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_an_unmeasured_figure_is_no_data_and_not_zero`
