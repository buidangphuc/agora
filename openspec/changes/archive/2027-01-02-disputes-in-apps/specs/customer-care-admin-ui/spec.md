## MODIFIED Requirements

### Requirement: The customer care team works end to end

A group with `dispute.view`, `dispute.decide`, `user.view` and `order.view` SHALL be enough to open the customer page, to find a dispute in the queue "Đang khiếu nại" of the work page, to see the card of its return and to decide it, and SHALL open no other queue and no other page than those of these permissions.

#### Scenario: Customer care team: Decides a dispute
- **WHEN** a member of the group signs in, opens the customer page of a buyer with a dispute and decides it
- **THEN** the dispute is decided and the audit log names the member
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/customer_care_team.feature` `Customer care team: Decides a dispute`

#### Scenario: Customer care team: Another team is refused
- **WHEN** a member of a voucher group opens the dispute page and calls `ListDisputes`
- **THEN** the page says "Không có quyền" and the call answers HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/customer_care_team.feature` `Customer care team: Another team is refused`

#### Scenario: Customer care team: A customer page without the order part
- **WHEN** a member with `user.view` and `dispute.view` opens the customer page of a buyer who has an order and a dispute
- **THEN** the page shows the account and the dispute and has no order part
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/customer_care_team.feature` `Customer care team: A customer page without the order part`
