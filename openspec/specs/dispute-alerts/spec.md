# dispute-alerts Specification

## Purpose
Alerts and runbook steps for disputes that wait too long and holds that no dispute confirmed.

## Requirements

### Requirement: A dispute that waits raises an alert

`DisputeTooOld` SHALL fire while `marketplace_order_dispute_holds{state="old"}` is above 0 for 5 minutes, and `DisputeHoldUnconfirmed` while the same gauge with `state="unconfirmed"` is, both as a warning with the number in the summary. Compose and the cluster SHALL load the same rules. The runbook SHALL name for each alert what to look at first, SHALL say how staff send a ruling again that waits for an open claim or an earlier dispute, and SHALL say that a hold is closed by hand only after the consumer `order.dispute` has no lag and `engagement` has no parked row, and never while a dispute of the return is stored whose events did not arrive.

#### Scenario: Dispute alerts: Each alert fires alone

- **WHEN** one of the two series is 1 for 10 minutes on two instances and the other is 0, and then both are 0
- **THEN** only its alert fires, once, with the number in its summary and the runbook, the other does not fire, and at the end none does
- **VERIFIED BY**: `infra/observability/tests/test_dispute_alerts.py` `test_each_alert_fires_alone`, `infra/observability/tests/test_dispute_alerts.py` `test_without_a_waiting_dispute_nothing_fires`

#### Scenario: Dispute alerts: The cluster has the same rules

- **WHEN** the rules of compose and the copy for the cluster are compared
- **THEN** they are equal
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_the_cluster_copy_equals_the_rule_file`

#### Scenario: Dispute alerts: Every alert has its row in the runbook

- **WHEN** the test reads the names of the group `marketplace-dispute` and `docs/runbooks/alerts.md`
- **THEN** each name has a row in the table and a section of its own
- **VERIFIED BY**: `infra/observability/tests/test_dispute_alerts.py` `test_the_runbook_names_each_alert`
