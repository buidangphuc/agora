## MODIFIED Requirements

### Requirement: Register sends the referral code from the link or the cookie

`/register` SHALL pass `?ref` to the form, and `registerAction` SHALL send `referral_code` in `AuthService.Register` using, in order,
the `ref` form field then the `agora_ref` cookie, each only when it matches `^[A-Za-z0-9_-]{1,32}$`. A successful register SHALL delete `agora_ref`.
Registration SHALL never fail because of the referral code, and `returnUrl` SHALL still be honoured.

#### Scenario: S10 Register with ?ref
- **WHEN** a visitor on `/register?ref=ABC123` submits a valid phone number, address and password
- **THEN** the system SHALL call `Register` with `referral_code="ABC123"` and redirect to the safe `returnUrl` or `/`

#### Scenario: S11 Register with only the cookie, then cookie cleared
- **WHEN** a visitor with cookie `agora_ref=ABC123` and no `ref` field registers successfully
- **THEN** the system SHALL send `referral_code="ABC123"`
- **AND** the response SHALL delete `agora_ref` (Set-Cookie with `Max-Age=0`)
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S11 falls back to the cookie and deletes it after success`

#### Scenario: S12 Field wins over cookie (boundary)
- **WHEN** the form field `ref=NEW1` and the cookie `agora_ref=OLD1` are both present
- **THEN** the system SHALL send `referral_code="NEW1"`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S12 the field wins over the cookie`

#### Scenario: S13 Malformed code is ignored (error)
- **WHEN** the `ref` field is `bad code!` or longer than 32 characters and no valid cookie exists
- **THEN** the system SHALL send an empty `referral_code` and still register the user
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S13 a ref field that %s is ignored and register still succeeds`

#### Scenario: S14 Failed register keeps the cookie (error)
- **WHEN** `Register` fails with AlreadyExists
- **THEN** the system SHALL return "Số điện thoại đã được đăng ký." and SHALL NOT delete `agora_ref`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S14 a failed register returns the taken-phone error and keeps the cookie`

#### Scenario: S15 No code, no field
- **WHEN** a visitor with neither `ref` nor cookie registers
- **THEN** the system SHALL send an empty `referral_code` and issue no Set-Cookie for `agora_ref`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S15 no field and no cookie sends an empty code and touches no agora_ref cookie`

#### Scenario: S16 returnUrl still honoured
- **WHEN** `/register?returnUrl=/cart&ref=ABC123` is submitted successfully
- **THEN** the system SHALL redirect to `/cart` and send `referral_code="ABC123"`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `S16 returnUrl is honoured together with ref`
