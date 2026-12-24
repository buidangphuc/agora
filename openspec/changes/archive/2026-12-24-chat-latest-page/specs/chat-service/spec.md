## ADDED Requirements

### Requirement: A thread is read from its newest message back

`GetThreadMessages` SHALL count its pages from the newest message: page 1 SHALL hold the newest messages of the thread, and
each further page the messages directly before the page in front of it. Inside a page the messages SHALL be ordered oldest
first. The order SHALL be by creation time and then by message id, so that messages with an equal time have one fixed place.
While no message is added, the pages of a thread SHALL hold every message exactly once. A message that arrives between two
reads moves older messages to later pages, so a later page can repeat messages but SHALL NOT skip one.

#### Scenario: The first page holds the newest messages
- **WHEN** a thread holds 60 messages and a participant reads it without a cursor
- **THEN** the page holds messages 11 to 60 in this order, the total is 60, and the next page holds messages 1 to 10 in this order
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/chat_pg_test.go` `TestThreadPagesStartAtTheNewestMessage`

#### Scenario: Equal timestamps give no gap and no repeat
- **WHEN** a thread holds 60 messages with the same creation time and is read in pages of 7
- **THEN** the pages together hold every message exactly once, and page after page the ids go down
- **VERIFIED BY**: `contexts/messaging/chat/internal/store/chat_pg_test.go` `TestThreadPagesWithEqualTimestampsHaveNoGapOrRepeat`

#### Scenario: The cursor walks back in time
- **WHEN** a participant reads a thread of 120 messages with page size 50, following the returned cursors
- **THEN** the pages hold messages 71 to 120, 21 to 70 and 1 to 20, and the last one has no cursor
- **VERIFIED BY**: `contexts/messaging/chat/internal/app/run_test.go` `TestThreadCursorWalksBackInTime`

### Requirement: The buyer app shows the newest messages of a long thread and loads older ones on request

The buyer app SHALL open a thread at its newest page. While the thread has older messages that are not loaded, the app SHALL
show the button "Xem tin nhắn cũ hơn" above the first message. The button SHALL add the older messages above the loaded ones,
each message once, and SHALL keep the reading position. The periodic refresh SHALL merge the newest page into the loaded
messages by message id: a new or changed message appears and loaded older messages stay. When the newest page shares no
message with the loaded ones, it SHALL replace them, so that no gap is hidden. A failed load SHALL say so and keep the button.

#### Scenario: A long conversation shows its newest messages and loads older ones on request
- **WHEN** a buyer opens a conversation of 60 messages in the buyer app, then presses "Xem tin nhắn cũ hơn", and the seller then sends message 61
- **THEN** message 59 is shown and message 10 is not; after the button message 1 is shown; message 61 appears without a reload and message 1 stays
- **VERIFIED BY**: `e2e/tests/e2e/features/chat/chat_latest_page.feature` `A long conversation shows its newest messages and loads older ones on request`

#### Scenario: The older page is added above the loaded messages
- **WHEN** the reader presses the button on a thread with one more page, and the older page repeats a message that is already loaded
- **THEN** the older messages stand above the loaded ones, the repeated message is shown once, and the button is gone
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `adds the older page above the loaded messages and drops the button on the last page`

#### Scenario: A page that holds only loaded messages is skipped
- **WHEN** so many messages arrived that the next page repeats only loaded messages
- **THEN** the same press loads the page after it
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `goes on to the next page when a page holds only loaded messages`

#### Scenario: A refresh keeps the loaded older messages
- **WHEN** older messages are loaded and a refresh, or a new render of the page, brings a newest page with a new message
- **THEN** the new message appears at the end and the older messages stay
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps loaded older messages when a refresh brings a new message`, `apps/buyer/src/features/chat/Chat.test.tsx` `keeps loaded older messages when the page renders again`

#### Scenario: A newest page without a shared message replaces the list
- **WHEN** a refresh brings a newest page that shares no message with the loaded ones
- **THEN** only the newest page is shown, with the button for the messages before it
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `replaces the list when the newest page shares no message with it`

#### Scenario: A failed load keeps the button
- **WHEN** the call for the older page fails
- **THEN** the loaded messages stay, an error is shown, and a second press tries the same page again
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps the button and says so when the older page does not load`

#### Scenario: An older page of another thread is dropped
- **WHEN** the reader presses the button and opens another thread before the older page arrives
- **THEN** no message of the first thread is shown in the second
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `drops an older page that arrives after a thread switch`

#### Scenario: Loading older messages keeps the reading position
- **WHEN** an older page is added above the loaded messages
- **THEN** the distance from the reading position to the end of the conversation stays the same, and only a new last message scrolls to the end
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps the reading position when older messages are added`
