## MODIFIED Requirements

### Requirement: Closing and suspending are two facts

A shop SHALL store `closed_by_owner` and `suspended`. Its status SHALL be SUSPENDED when it is suspended, else CLOSED when the owner closed it, else ACTIVE. `CloseShop` and `ReopenShop` SHALL change only the first. `SetShopSuspension` SHALL need a user with `shop.suspend`, SHALL change only the second and SHALL store a reason code (`prohibited_goods`, `counterfeit`, `fraud`, `undelivered_orders`, `complaints`, `identity_unverified`, `other`) and a note of at most 500 characters, which is required for `other`. The database SHALL hold the same rules. It SHALL write the audit entry `shop.set_suspension` with the target type `shop`, the shop id, `suspended`, the reason code and the length of the note before the commit; IF that fails, THEN it SHALL be `UNAVAILABLE` with nothing changed.

#### Scenario: Status: Suspend, close, reopen
- **WHEN** staff suspend a shop, the owner closes and reopens it, and staff lift the suspension
- **THEN** the status is SUSPENDED until the last call and then ACTIVE
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/suspension_test.go` `TestReopeningDoesNotLiftASuspension`

#### Scenario: Status: Audit is down
- **WHEN** staff suspend a shop while the audit write fails
- **THEN** the call is `UNAVAILABLE` and the shop stays active
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/suspension_test.go` `TestASuspensionWithoutAuditIsRefused`

#### Scenario: Status: Who may suspend
- **WHEN** the owner of the shop, a voucher member and a token with `admin` without `shop.suspend` suspend it
- **THEN** each is `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/access_test.go` `TestOnlyStaffWithThePermissionSuspend`

#### Scenario: Status: From the owner to the staff
- **WHEN** a seller opens a shop, a member of a group with `shop.view` and `shop.suspend` suspends it, and the seller closes and reopens it
- **THEN** a visitor reads the status SUSPENDED until the member lifts it, and the audit log has both changes
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_service.feature` `Shop: From the owner to the staff`

#### Scenario: Status: A suspension needs a code

- **WHEN** staff suspend without a known code, with `other` and no note, or with a note over 500 characters
- **THEN** each is `INVALID_ARGUMENT` with its own reason; with a code the owner reads it, a visitor does not, and the lift clears it
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/refusal_test.go` `TestASuspensionNeedsACodeAndOtherNeedsANote`

### Requirement: Everybody reads a shop, and only some read where it sends from

`GetShop` SHALL find a shop by id, slug or owner id and `BatchGetShops` SHALL return id, owner, name and slug for at most 100 ids in all, with one query, leaving out unknown ones. Both SHALL need `shop.read`. `ward_code` and `suspend_reason_code` SHALL be set only when the caller is the owner or a user with `shop.view`. `suspend_reason`, the note of staff, SHALL be set only for a user with `shop.view`. `ListMyShops` SHALL return a list. An id, slug or query with a NUL character SHALL be `INVALID_ARGUMENT`. `ListShopsForStaff` SHALL need a user with `shop.view` and filter by the start of the name, the slug, the owner and the status, newest first, using an index.

#### Scenario: Read a shop: A visitor
- **WHEN** a visitor reads a shop by id, by slug and by owner
- **THEN** the three answers are equal and hold no ward and no reason
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/read_shop_test.go` `TestAVisitorSeesNoWard`; `e2e/tests/e2e/features/shop/shop_service.feature` `Shop: A visitor reads it without the ward`

#### Scenario: Read a shop: The owner and staff
- **WHEN** the owner and a member with `shop.view` read a suspended shop
- **THEN** both see the ward and the reason code, and only the member sees the note
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/read_shop_test.go` `TestTheOwnerAndStaffSeeTheWard`

#### Scenario: Read a shop: Too many ids
- **WHEN** 101 ids are asked for
- **THEN** it fails with `INVALID_ARGUMENT`, and 100 with 3 unknown give 97 rows
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/read_shop_test.go` `TestABatchHasALimit`

#### Scenario: Read a shop: The staff list
- **WHEN** staff filter by name, by status and with a wrong cursor
- **THEN** the first two give the matching shops through an index, the last is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/shop/shop/internal/store/staff_list_pg_test.go` `TestTheStaffListUsesItsIndexes`; `contexts/shop/shop/internal/rpc/read_shop_test.go` `TestTheStaffListFilters`

#### Scenario: Read a shop: A NUL character
- **WHEN** a slug, a shop id of a batch or an owner id of a batch holds a NUL character
- **THEN** it fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/read_shop_test.go` `TestANulCharacterIsAnInvalidArgument`

## ADDED Requirements

### Requirement: A refused shop call names its reason

Every refusal of a shop rule SHALL carry an ErrorInfo reason of the domain `shop`, with the limit as metadata where the rule has one. Two causes SHALL NOT share a reason.

#### Scenario: Refusals: A shop field names its reason

- **WHEN** a seller sends a name, tagline, slug or banner key that breaks one rule
- **THEN** the call is `INVALID_ARGUMENT` with the reason of that rule
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/refusal_test.go` `TestARefusedShopFieldNamesItsReason`

#### Scenario: Refusals: A taken slug and a stale version

- **WHEN** a slug is taken or the expected version is old
- **THEN** the reasons are `SLUG_TAKEN` and `SHOP_CHANGED`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/refusal_test.go` `TestATakenSlugAndAStaleVersionNameTheirReasons`

#### Scenario: Refusals: A refused banner upload

- **WHEN** a banner of a wrong type or over 10 MiB is asked for
- **THEN** the reasons are `BANNER_TYPE` and `BANNER_SIZE`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/refusal_test.go` `TestABannerUploadNamesWhatIsWrong`

### Requirement: The name and tagline of a shop are screened

A shop name or tagline that holds a phone number, a link, an email address or a listed word SHALL be refused, and the database SHALL hold the suspension codes and the ward format.

#### Scenario: Screening: A new shop is screened

- **WHEN** a shop is opened with a phone number in its name, or with a ward of another province
- **THEN** it is refused with `SHOP_NAME_REFUSED` or `WARD_NOT_IN_PROVINCE`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/refusal_test.go` `TestACreatedShopIsScreened`

#### Scenario: Screening: The database holds the codes

- **WHEN** a row with an unknown code, a suspension without a code, `other` without a note or a bad ward is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/shop/shop/internal/store/checks_pg_test.go` `TestTheChecksOfAShopMatchTheGoRules`

