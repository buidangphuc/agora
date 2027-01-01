# customer-care-admin-ui Specification

## Purpose
The dispute page and the customer page of the admin app, and what each permission shows there.

## Requirements

### Requirement: The admin app has a dispute page

`/admin/disputes` SHALL list the disputes for a user with `dispute.view` and SHALL offer the actions of the state machine only with `dispute.decide`. `/admin/cases?tab=disputes`, and `/admin/cases?dispute=<id>` with no tab, SHALL redirect to it with `status`, `cursor` and `dispute`. The dispute detail SHALL link the claimant and the defendant to their customer page. Without `dispute.view` the page SHALL say "Không có quyền" and call nothing.

#### Scenario: Dispute page: By permission
- **WHEN** members with `dispute.view`, with both permissions and with neither open the page
- **THEN** the first sees no action, the second sees the actions, the third sees "Không có quyền" and nothing is called
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `shows each part by its permission`

#### Scenario: Dispute page: Refused
- **WHEN** a token with `admin` only calls the resolve action
- **THEN** the action is refused with "Không có quyền" and `ResolveDispute` is not called
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `refuses the action without dispute.decide`

### Requirement: A customer page shows one person by permission

`/admin/customers/[userId]` SHALL show the account with `user.view`, the orders as buyer with `order.view` and the disputes with `dispute.view`. A part without its permission SHALL be left out and its RPC SHALL NOT be called. A user with none of the three SHALL get "Không có quyền". One failing part SHALL show its own error and leave the others. The user list and the buyer of an order SHALL link to this page. The access log SHALL name the route `/admin/customers/[userId]` and not the user id.

#### Scenario: Customer page: Parts
- **WHEN** members with one, two and three of the permissions open the page of a user
- **THEN** each sees only the parts of their permissions and only those RPCs are called
- **VERIFIED BY**: `apps/admin/src/app/admin/customers/[userId]/page.test.tsx` `reads each part only with its permission`

#### Scenario: Customer page: Refused
- **WHEN** a visitor and a signed-in buyer without any of the three permissions open the page
- **THEN** the visitor is sent to the login, the buyer does not see the user and gets 403 "Không có quyền", and nothing is called
- **VERIFIED BY**: `apps/admin/src/app/admin/customers/[userId]/page.test.tsx` `calls nothing without a permission`

#### Scenario: Customer page: Access log
- **WHEN** a request for the page of a customer is logged
- **THEN** the line names the route and not the user id
- **VERIFIED BY**: `apps/admin/src/lib/access-log.test.ts` `keeps the customer id out of the log`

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
