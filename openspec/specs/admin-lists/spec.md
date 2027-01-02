# admin-lists Specification

## Purpose
Defines how the lists and queues of the admin app page, filter, tag a state and report a failed read.

## Requirements

### Requirement: A list can go back

A list of the admin app that pages by cursor SHALL offer "Trang đầu", "Trang trước" and "Trang sau" with the page number, SHALL keep the earlier cursors in the URL, and SHALL keep its filter while it pages.

#### Scenario: Admin lists: A later page leads back
- **WHEN** a member of staff is on the third page of orders, returns, refunds, disputes or accounts
- **THEN** the previous page, the next page and the first page are linked with the same filter
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `offers first, previous and next on %s`; `apps/admin/src/app/admin/queues.test.tsx` `offers first, previous and next on %s`

#### Scenario: Admin lists: One page has no pager
- **WHEN** a list has no other page
- **THEN** it is drawn without a pager
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `offers no pager without another page`

### Requirement: The chosen filter is visible

A status filter of a list SHALL be the shared filter bar, which SHALL draw the chosen value differently and mark it with `aria-current`.

#### Scenario: Admin lists: The chosen filter stands out
- **WHEN** a member of staff opens returns, refunds or disputes
- **THEN** one value is marked and looks different from the others
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `marks it on %s`; `apps/admin/src/app/admin/queues.test.tsx` `marks it on %s`

#### Scenario: Admin lists: One order marks no filter
- **WHEN** the refunds are narrowed to one order
- **THEN** a status filter is not marked
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `marks no status filter`

### Requirement: A failed read offers a retry

A list whose read fails SHALL show the shared error state with "Thử lại". A filter that was typed wrong SHALL show its message without a retry.

#### Scenario: Admin lists: A failed list is read again
- **WHEN** the read of a list or of an order statement fails and the person presses "Thử lại"
- **THEN** the page is read again
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `reads again on %s`; `apps/admin/src/app/admin/lists.test.tsx` `offers no retry for a filter the person typed wrong`; `apps/admin/src/app/admin/queues.test.tsx` `reads again on %s`; `apps/admin/src/app/admin/queues.test.tsx` `offers no retry for a range typed wrong`

### Requirement: A state is a tag with one tone per meaning

The state of an order, a payment, a refund, a dispute and an account SHALL be drawn with the shared status tag, whose tone says waiting, running, done, refused or stopped.

#### Scenario: Admin lists: States look alike
- **WHEN** a member of staff reads a list with a state
- **THEN** the state is a tag with the tone of its meaning
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `tags the status of an order`; `apps/admin/src/app/admin/lists.test.tsx` `tags the status of a refund`; `apps/admin/src/app/admin/lists.test.tsx` `tags the status of a dispute`; `apps/admin/src/app/admin/lists.test.tsx` `tags the status of an account`; `apps/admin/src/app/admin/lists.test.tsx` `tags the status of a payment`; `apps/admin/src/app/admin/queues.test.tsx` `tags a shop`; `apps/admin/src/app/admin/queues.test.tsx` `tags a report`

#### Scenario: Admin lists: An unknown state is not done
- **WHEN** an account has a state the app does not know
- **THEN** the tag is not drawn as done
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `does not tag an unknown account state as done`

### Requirement: A list shows that it is loading

The route of a list SHALL have a loading state.

#### Scenario: Admin lists: Loading is shown
- **WHEN** a list is still being read
- **THEN** the page shows the shared skeleton and does not stay blank
- **VERIFIED BY**: `apps/admin/src/app/admin/lists.test.tsx` `has a loading state: %s`; `apps/admin/src/app/admin/queues.test.tsx` `has a loading state: %s`

### Requirement: Two lists of one page page apart

A page with two cursor lists SHALL page each one on its own and SHALL keep the place of the other.

#### Scenario: Admin lists: One list pages and the other stays
- **WHEN** a member of staff pages one list of the wallet adjustments
- **THEN** the other list keeps its page and does not move
- **VERIFIED BY**: `apps/admin/src/app/admin/queues.test.tsx` `pages the two lists of the adjustments apart`; `packages/web/ui/src/adapters/Pagination.test.tsx` `pages by its own keys and keeps the other list`

### Requirement: The overview names goods value

The description of the overview SHALL say goods value and SHALL NOT say revenue.

#### Scenario: Admin lists: The overview says goods value
- **WHEN** a member of staff opens the overview
- **THEN** its description says goods value and does not say revenue
- **VERIFIED BY**: `apps/admin/src/app/admin/queues.test.tsx` `calls its money goods value, not revenue`
