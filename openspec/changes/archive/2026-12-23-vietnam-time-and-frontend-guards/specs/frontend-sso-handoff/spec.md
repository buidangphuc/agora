## ADDED Requirements

### Requirement: safeNext rejects control characters

`safeNext` of `@fe-platform/session` SHALL return `/` for a path that contains an ASCII control character or a backslash, because a browser removes tabs and line breaks from a URL.

#### Scenario: Hand-off: A next with a control character falls back to the home page
- **WHEN** `safeNext` is called with a slash, a tab, a line feed or a carriage return, and `/evil.com`
- **THEN** it returns `/`
- **VERIFIED BY**: `fe-platform/packages/session/src/server.test.ts` `rejects control characters that a browser strips from a URL`

#### Scenario: Hand-off: An invalid next never leaves the app
- **WHEN** a hand-off is confirmed or refused with a `next` that contains a tab, a line feed or a backslash
- **THEN** the redirect stays on the app's own origin and `next` is replaced by `/`
- **VERIFIED BY**: `fe-platform/packages/session/src/handoff.test.ts` `never leaves the app for a next with a control character`
