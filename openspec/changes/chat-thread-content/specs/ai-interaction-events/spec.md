## MODIFIED Requirements

### Requirement: The seller chat copilot reports shown, accepted and edited

`ChatView` SHALL emit `{surface=chat_copilot, action=shown}` once per copilot load that returns at least one suggestion, `{action=accepted}` when a copilot chip is inserted into the composer, and `{action=edited}` once per inserted suggestion when the composer text is first changed to differ from it before sending; `listingId` = the active thread's listing when it has one. Buyer quick-reply chips and a copilot load with zero suggestions or an error SHALL NOT emit. A viewer who is not the thread's seller has no copilot and SHALL NOT emit `chat_copilot` events.

#### Scenario: Suggestions render and are reported once
- **WHEN** the seller clicks "Gợi ý AI" and the mock AI returns 3 suggestions
- **THEN** exactly one `chat_copilot` `shown` is queued, even after the seller types or the thread list re-renders
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `reports shown once per copilot load`; `apps/buyer/src/features/chat/Chat.test.tsx` `reports shown once per copilot load`

#### Scenario: Inserting a suggestion reports accepted
- **WHEN** the seller clicks a suggestion chip
- **THEN** the composer holds that suggestion and exactly one `chat_copilot` `accepted` is queued
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `reports accepted on insert`; `apps/buyer/src/features/chat/Chat.test.tsx` `reports accepted on insert`

#### Scenario: Inserting a second suggestion reports a second accepted and re-arms edited
- **WHEN** after inserting suggestion A and editing it (one `edited`), the seller clicks suggestion B and edits again
- **THEN** a second `chat_copilot` `accepted` is queued and exactly one more `edited` follows the second edit (two `accepted`, two `edited` in total)
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `second insert re-arms edited`; `apps/buyer/src/features/chat/Chat.test.tsx` `second insert re-arms edited`

#### Scenario: Changing the inserted suggestion reports edited once
- **WHEN** after inserting a suggestion the seller types 3 more characters
- **THEN** exactly one `chat_copilot` `edited` is queued (not one per keystroke); sending the message as-is without any change queues no `edited`
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `reports edited once and only when changed`; `apps/buyer/src/features/chat/Chat.test.tsx` `reports edited once and only when changed`

#### Scenario: No suggestions or a failed load reports nothing
- **WHEN** the copilot call returns an empty list or fails
- **THEN** zero `ai_interaction` events are queued
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `reports nothing for empty or failed copilot` (unit-only: cannot be produced with mock ai or without a browser, AGENTS.md 9b; its FEATURES entry is `not-testable`)

#### Scenario: Not the owner of the thread, no copilot and no copilot events
- **WHEN** a buyer opens a thread (and, in the unit test, clicks a quick-reply chip)
- **THEN** the "Gợi ý AI" button is absent and zero `ai_interaction` events are queued
- **VERIFIED BY**: `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`; `apps/buyer/src/features/chat/Chat.test.tsx` `buyer quick replies emit nothing`
