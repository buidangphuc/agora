## ADDED Requirements

### Requirement: The chat claims no presence

The buyer chat SHALL show no "Trực tuyến" label and no online dot, and the chat bubble SHALL NOT pulse.

#### Scenario: The chat claims no one is online
- **WHEN** a buyer opens a conversation
- **THEN** no online label or dot is shown
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `claims no one is online`

#### Scenario: The chat bubble does not pulse
- **WHEN** the bubble is drawn
- **THEN** it does not pulse
- **VERIFIED BY**: `apps/buyer/src/components/ui/FloatingChatBubble.test.tsx` `shows no pulse, because no presence data stands behind it`
