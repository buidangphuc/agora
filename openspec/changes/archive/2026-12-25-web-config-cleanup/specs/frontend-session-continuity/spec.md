## ADDED Requirements

### Requirement: Claims of the access token are read as UTF-8

`@fe-platform/session` SHALL decode the payload of the access token as UTF-8, so a Vietnamese display name is shown as it was entered. A token that
cannot be read SHALL still give no principal.

#### Scenario: A Vietnamese display name is read unchanged
- **WHEN** a token carries the name "Nguyễn Văn Ánh"
- **THEN** the principal has the name "Nguyễn Văn Ánh", and a malformed token gives no principal
- **VERIFIED BY**: `packages/web/session/src/token.test.ts` `reads a Vietnamese name as UTF-8`
