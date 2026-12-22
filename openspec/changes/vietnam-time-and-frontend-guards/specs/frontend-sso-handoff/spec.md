## ADDED Requirements

### Requirement: safeNext rejects control characters

`safeNext` of `@fe-platform/session` SHALL return `/` for a path that contains an ASCII control character or a backslash, because a browser removes tabs and line breaks from a URL.

#### Scenario: Hand-off: A next with a control character falls back to the home page
- **WHEN** `safeNext` is called with a slash, a tab, a line feed or a carriage return, and `/evil.com`
- **THEN** it returns `/`
- **VERIFIED BY**: `fe-platform/packages/session/src/server.test.ts` `rejects control characters that a browser strips from a URL`
