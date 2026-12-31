## MODIFIED Requirements

### Requirement: Share links are created and resolved with unchanged behaviour

`platform.sharing.v1.SharingService` SHALL keep serving `CreateShareLink` and `ResolveShareLink` on the gRPC port of `referral` (50062 in compose), next to `ReferralService`. `CreateShareLink(target_kind, target_id, utm)` SHALL return `InvalidArgument` when `target_kind` is `UNSPECIFIED` or outside the enum `ShareTargetType` (`LISTING`, `SHOP`, `SELLER`, `REFERRAL`), when `target_id` is empty, when `target_id` has more than 128 runes, or when `utm` has more than 10 keys, a key longer than 32 runes or a value longer than 128 runes (validation runs before any store access and the error message names the field, never the value), SHALL mint a 7-character base62 `short_code` with `crypto/rand`, SHALL retry up to 5 times on a code collision, and SHALL accept anonymous callers. A new link SHALL store an empty preview title, description and image URL. `ResolveShareLink(short_code)` SHALL return `InvalidArgument` on an empty code and `NotFound` on an unknown code, and SHALL otherwise atomically increment `click_count` and return the target, `utm`, `og_meta` and the post-increment `click_count`. A cancelled or expired request context SHALL reach the caller as `Canceled` or `DeadlineExceeded` without the cause; any other error that is not a domain error SHALL reach the caller as `Internal` with message `internal error` and no cause. These behaviours SHALL be implemented in `internal/sharelink` (no grpc import) behind `internal/rpc`, over `internal/store`.

#### Scenario: A created share link resolves back to its target
- **WHEN** `CreateShareLink` is called with target `listing` / `listing_001` and then `ResolveShareLink` is called with the returned code
- **THEN** the resolve response carries target `listing` / `listing_001` and an `og_meta` with empty title, description and image URL, and `click_count` is 1
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/sharing_test.go` `TestSharingHandlerCreateThenResolve_HandlerRoundTrip`; `contexts/growth/referral/internal/app/share_access_test.go` `TestShareLinkAccessPerForwardedPrincipal`

#### Scenario: Handler round trip returns the stored link
- **WHEN** the `rpc` handler creates a link for `listing` / `abc` and resolves the returned code
- **THEN** the resolved target equals the created target and the code has 7 base62 characters
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerCreateThenResolve_HandlerRoundTrip`

#### Scenario: Unknown short code is NotFound
- **WHEN** `ResolveShareLink` is called with a well-formed code that was never created
- **THEN** the call fails with code `NotFound`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerResolveUnknownIsNotFound`

#### Scenario: Empty target or empty code is InvalidArgument
- **WHEN** `CreateShareLink` is called with no `target_kind`, then with an empty `target_id`, and `ResolveShareLink` is called with an empty code
- **THEN** each of the three calls fails with code `InvalidArgument`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerCreateInvalidArgument`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingErrorTable`

#### Scenario: Each resolve increments click_count by exactly one
- **WHEN** a created link is resolved 3 times
- **THEN** the three responses carry `click_count` 1, 2 and 3
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestResolveIncrementsClickCount`

#### Scenario: A target type outside the allow-list is refused
- **WHEN** `CreateShareLink` is called with a `target_kind` number outside the enum
- **THEN** the call returns `InvalidArgument` naming the target type, and no row is stored
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateRejectsTargetTypeOutsideAllowList`

#### Scenario: Each allowed target type is accepted
- **WHEN** `CreateShareLink` is called once with each of `listing`, `shop`, `seller` and `referral`
- **THEN** all four calls succeed and each resolves to its own target type
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateAcceptsEveryAllowedTargetType`

#### Scenario: A target id is capped at 128 runes
- **WHEN** `CreateShareLink` is called with a `target_id` of 128 runes, then of 129 runes
- **THEN** the first succeeds and the second returns `InvalidArgument` naming `target_id`, and the second stores no row
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateTargetIDCapBoundary`

#### Scenario: The UTM map is bounded
- **WHEN** `CreateShareLink` is called with 10 utm keys, with 11, with a 33-rune key and with a 129-rune value
- **THEN** the first succeeds and the other three return `InvalidArgument` naming `utm`, and the error text does not contain the key or value
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateUTMBounds`

#### Scenario: A nil UTM map is stored as an empty object
- **WHEN** `CreateShareLink` is called with no UTM and the link is resolved
- **THEN** the resolved `utm` is empty and the call succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateWithNilUTM`

#### Scenario: Mint retries on collision and then gives up
- **WHEN** the store reports a code collision on each of 5 consecutive attempts
- **THEN** `CreateShareLink` fails after exactly 5 store attempts with a non-domain error that reaches the caller as `Internal` `internal error`
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateGivesUpAfterFiveCollisions`

#### Scenario: A non-domain error hides its cause
- **WHEN** the store returns `errors.New("dial tcp 10.0.0.9: refused")` during a resolve
- **THEN** the caller receives code `Internal`, message `internal error`, and the message does not contain `10.0.0.9`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingErrorHidesInternalCause`
