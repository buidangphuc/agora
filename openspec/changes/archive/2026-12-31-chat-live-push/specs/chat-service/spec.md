## ADDED Requirements

### Requirement: The buyer app keeps an open conversation up to date over a live stream

While a conversation is open in a visible tab, the buyer app SHALL hold one `/api/events/live` stream for the room of that
thread and SHALL read the newest page when the stream opens and on each hint. Hints that arrive during a read SHALL be joined
into one further read. The app SHALL also read the newest page every 30 seconds while the stream is open and every 4 seconds
while it is not. When the stream closes or sends `unauthenticated`, the app SHALL first read the newest page, which renews the
session, and then open the stream again after 1, 2, 4 and 8 seconds; after 5 failures in a row it SHALL stop until the thread
changes or the tab is shown again. A hidden tab SHALL hold no stream and make no reads. A page that arrives after a switch to
another thread SHALL be dropped.

#### Scenario: A seller's message appears in the open conversation of the buyer
- **WHEN** a buyer has a conversation open in the buyer app with its live stream connected, and the seller sends a message
- **THEN** the message shows in the browser of the buyer within 10 seconds, without a reload and before the 30-second poll
- **VERIFIED BY**: e2e `e2e/tests/e2e/features/chat/chat_live_push.feature` `A seller's message appears in the open conversation of the buyer`

#### Scenario: A hint reads the newest page once
- **WHEN** the stream opens, and then one hint arrives
- **THEN** the app reads the newest page once for each and shows the new message
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `reads the newest page when the stream opens and once per hint`

#### Scenario: Hints during a read are joined
- **WHEN** ten hints arrive while the newest page is being read
- **THEN** exactly one more read follows
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `joins the hints that arrive during a read into one more read`

#### Scenario: The poll slows down while the stream is open
- **WHEN** the stream is not open yet, then opens, then closes
- **THEN** the newest page is read every 4 seconds, then every 30 seconds, then every 4 seconds again
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `polls every 4 seconds without a stream and every 30 seconds with one`

#### Scenario: A lost stream is opened again after a read
- **WHEN** the stream closes, or sends the `unauthenticated` event
- **THEN** the app closes it, reads the newest page, and only after that read opens a new stream
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `reads the newest page before it opens a closed stream again`, `opens the stream again after the unauthenticated event`

#### Scenario: Five failures in a row end the attempts
- **WHEN** the stream fails five times in a row without opening
- **THEN** no sixth stream is opened, the 4-second poll goes on, and showing the tab again starts a new attempt
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `waits longer after each failure and stops after five`

#### Scenario: A hidden tab holds no stream
- **WHEN** the tab is hidden for a minute and then shown
- **THEN** the stream is closed and nothing is read while it is hidden, and a new stream is opened when it is shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/liveThread.test.ts` `closes the stream of a hidden tab and opens it when shown`

#### Scenario: A page of another thread is dropped
- **WHEN** the reader opens another thread while a page of the first one is still being read
- **THEN** no message of the first thread is shown in the second
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `drops a page of the first thread that arrives after a switch`, `keeps the open thread when the page renders the first thread again`

### Requirement: A sent message stays on the screen until the server returns it

The buyer app SHALL show a sent message at once and SHALL keep it at the end of the conversation through every refresh until a
page holds the server copy, which SHALL replace it, so that the message is shown exactly once. A message that could not be sent
SHALL be removed.

#### Scenario: A refresh during a send keeps the message
- **WHEN** a refresh without the sent message arrives before and after the send is confirmed, and then one with it
- **THEN** the message is shown exactly once each time
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `keeps a sent message through refreshes until the server copy arrives`

#### Scenario: The server copy arrives before the send is confirmed
- **WHEN** a refresh brings the server copy and the send is confirmed after it
- **THEN** the message is shown once after the confirmation
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `shows a message once when its server copy arrives before the confirmation`

#### Scenario: A message that could not be sent is removed
- **WHEN** the send fails
- **THEN** the message is no longer shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `removes a message that could not be sent`
