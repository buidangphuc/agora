# notice-audience Specification

## Purpose
Says that every notice belongs to one inbox, of the buyer or of the seller.

## Requirements

### Requirement: A notice belongs to one inbox

`notification` SHALL store with every notice whether it is for the person as a buyer or as a seller, and SHALL refuse a notice without it. `ListNotifications`, `GetUnreadCount` and `MarkAsRead` without an id SHALL take an audience and then touch only its notices; `total_unread` SHALL count the same ones. Without an audience they SHALL answer for both. A chat notice SHALL be for the seller when its reader is the seller of the thread.

#### Scenario: Notice audience: Two inboxes of one person

- **WHEN** a person who buys and sells has 3 unread notices as a buyer and 2 as a seller, lists each audience and marks all of the seller as read
- **THEN** the lists have 3 and 2 rows with the unread totals 3 and 2, and afterwards 3 and 0 are unread
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/audience_test.go` `TestTwoInboxesOfOnePerson`

#### Scenario: Notice audience: Every notice has one

- **WHEN** each handler of the service stores each notice that it can build
- **THEN** every row has the audience of the table of the design, and a notice without one is refused by the database
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/audience_test.go` `TestEveryNoticeHasAnAudience`

#### Scenario: Notice audience: Nobody reads the inbox of another person

- **WHEN** another user, a visitor and a service ask for the audience SELLER, and the person for an audience that does not exist
- **THEN** the user gets only the own notices, the visitor `Unauthenticated`, the service `PermissionDenied`, and the last call fails with `InvalidArgument`
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/audience_test.go` `TestNobodyReadsTheInboxOfAnotherPerson`

#### Scenario: Notice audience: One inbox stays fast

- **WHEN** one user has 10000 notices, half of them as a seller, and list, count and mark of one audience run 200 times each
- **THEN** the p95 of each is under 100 ms, and none reads the notices of the other audience
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/audience_pg_test.go` `TestOneInboxStaysFast`
