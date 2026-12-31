# user-display-name Specification

## Purpose
The optional name of an account, who may set it, and where others see it.

## Requirements

### Requirement: A user has an optional display name
A user SHALL have an optional display name of 1 to 40 characters after a trim, without control characters and without bidirectional control characters. `Register` SHALL accept one, and `AuthService.UpdateMyProfile` SHALL set it for the signed-in caller only; an empty value clears it. An invalid name SHALL fail `INVALID_ARGUMENT` with the reason `DISPLAY_NAME_INVALID`. `GetMyAccount` SHALL return it with the phone number of the caller. The erasure SHALL clear both, and the data export SHALL contain both.

#### Scenario: Display name: Bounds and characters
- **WHEN** a name of 1, 40 and 41 characters, one with a line break and one with a bidirectional override is set
- **THEN** the first two are stored trimmed and the others fail `INVALID_ARGUMENT` and change nothing
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_id_test.go` `TestNormalizeDisplayName`, `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestUpdateMyProfile`

#### Scenario: Display name: Only the signed-in user changes the own name
- **WHEN** an anonymous caller and a service principal call `UpdateMyProfile`
- **THEN** the first fails `UNAUTHENTICATED` at the gateway and the second `PERMISSION_DENIED`, and nothing changes
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestUpdateMyProfile`, `edge/gateway/internal/edge/auth_profile_test.go` `TestUpdateMyProfileNeedsAUser`

### Requirement: Other people see the display name and never a login
`GetPublicProfiles` SHALL return the display name, empty when there is none, and never a phone number, an email address or a part of a user id. `engagement` SHALL store the display name of the author with a new review and `chat` that of the sender with a new message, looked up with a limit of 300 ms. On an empty name or a failed lookup the name SHALL be stored empty and the write SHALL succeed; the apps SHALL write "Người mua" for a review and "Người dùng" for a message without a name.

#### Scenario: Display name: An account without a name exposes nothing
- **WHEN** a service asks for the profile of an account with a phone number and an address and no display name
- **THEN** the profile has an empty name
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/profile_test.go` `TestGetPublicProfiles_NoLoginIsExposed`

#### Scenario: Display name: A review carries the name of its author
- **WHEN** a review is written by a user with a name, by one without, and while `identity` does not answer
- **THEN** the review carries the name in the first case and none in the others, and is stored each time
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/review_name_test.go` `TestCreateReviewStoresTheDisplayName`

#### Scenario: Display name: A chat message carries the name of its sender
- **WHEN** a message is sent by a user with a name, by one without, and while `identity` does not answer
- **THEN** the message carries the name in the first case and none in the others, and is stored each time
- **VERIFIED BY**: `contexts/messaging/chat/internal/rpc/sender_name_test.go` `TestSendMessageStoresTheDisplayName`

#### Scenario: Display name: A buyer sets a name that others see
- **WHEN** a buyer sets a name on the account page, writes a review and a chat message, and a buyer without a name does the same
- **THEN** the review and the message carry the name of the first buyer and no name for the second
