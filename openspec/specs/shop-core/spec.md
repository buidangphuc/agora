# shop-core Specification

## Purpose
The shop as an entity of its own: opening, editing, closing and suspending it, its name and address, its images, and its end when the owner is erased.

## Requirements

### Requirement: A seller opens one shop

`CreateShop` SHALL need a principal of type user with `shop.write` and SHALL store a shop with a new UUID, which is never the user id, name, slug, province and ward, status active and version 1. A repeat of the same owner SHALL return the stored shop with `created` false. An empty slug SHALL become `shop-` and the first 12 hexadecimal digits of the shop id. The name SHALL have 1 to 80 characters without control characters; the slug SHALL match `^[a-z0-9]+(-[a-z0-9]+)*$` with 3 to 40 characters and SHALL NOT have the form of a UUID or be reserved (`admin`, `api`, `shop`, `shops`, `new`, `edit`, `seller`, `buyer`, `agora`, `support`, `help`, `login`, `settings`); the ward SHALL belong to the province. One unique index on the owner SHALL be the only place that forbids a second shop.

#### Scenario: Open a shop: The first one
- **WHEN** a seller opens "Nhà Sách An Nhiên" in a ward of Hà Nội without a slug
- **THEN** the shop is active with version 1, a slug made from its id, an id that differs from the user id, and one `ShopChanged`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/create_shop_test.go` `TestASellerOpensAShop`

#### Scenario: Open a shop: Two at the same time
- **WHEN** 20 calls of one seller run at the same time
- **THEN** there is one shop, one call has `created` true and all return the same id
- **VERIFIED BY**: `contexts/shop/shop/internal/store/shop_pg_test.go` `TestParallelCreatesGiveOneShop`

#### Scenario: Open a shop: Bad values
- **WHEN** the name is empty or has 81 characters, the slug is `ab`, `a--b`, `Admin`, `admin` or a UUID, or the ward is of another province
- **THEN** each call fails with `INVALID_ARGUMENT` and nothing is stored
- **VERIFIED BY**: `contexts/shop/shop/internal/shop/rules_test.go` `TestTheRulesOfAShop`

#### Scenario: Open a shop: A taken slug
- **WHEN** a second seller asks for the slug of the first
- **THEN** it fails with `ALREADY_EXISTS`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/create_shop_test.go` `TestASlugIsTakenOnce`

#### Scenario: Open a shop: Who may not
- **WHEN** a visitor, a buyer, a staff member and a seller who is restricted call it
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/access_test.go` `TestWhoMayCallWhat`

#### Scenario: Open a shop: A second row is refused
- **WHEN** a second row with the same owner id is inserted into the database
- **THEN** it fails on the unique index `shops_one_per_owner`
- **VERIFIED BY**: `contexts/shop/shop/internal/store/shop_pg_test.go` `TestASecondRowOfAnOwnerIsRefused`

### Requirement: The owner changes the shop with the version that was read

`UpdateShop` SHALL change only the fields that are set and SHALL need `expected_version` equal to the stored version, else `ABORTED` with nothing changed. A change SHALL raise the version by 1 and write one `ShopChanged` in the same transaction; a call that changes nothing SHALL do neither. Every write of an owner SHALL pass one function `canManage(principal, shop)`; another user SHALL get `PERMISSION_DENIED`, an unknown shop `NOT_FOUND`. A `banner_key` SHALL start with the shop id and `/` and SHALL NOT contain a control character.

#### Scenario: Change a shop: One field
- **WHEN** the owner sets the tagline with the present version
- **THEN** only the tagline and the version change
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/update_shop_test.go` `TestAnUpdateChangesOnlyWhatIsSet`

#### Scenario: Change a shop: An old version
- **WHEN** two updates use the same version
- **THEN** one wins and the other fails with `ABORTED`
- **VERIFIED BY**: `contexts/shop/shop/internal/store/shop_pg_test.go` `TestTwoUpdatesOfOneVersion`

#### Scenario: Change a shop: A banner of another shop
- **WHEN** the key starts with another shop id
- **THEN** it fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/update_shop_test.go` `TestABannerKeyBelongsToTheShop`

#### Scenario: Change a shop: Another seller
- **WHEN** another seller updates, closes, reopens and asks for an upload link
- **THEN** each call is `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/access_test.go` `TestOnlyTheOwnerManagesAShop`

#### Scenario: Change a shop: A control character in the banner key
- **WHEN** the key holds a NUL, a line break or a delete character after the shop id
- **THEN** it fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/update_shop_test.go` `TestABannerKeyHasNoControlCharacter`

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

### Requirement: Changes of a shop are announced without personal data

Every change SHALL write one `ShopChanged` to the outbox in its transaction, on `shop.events` with the shop id as key and with status, province and version. No event SHALL hold the name, the ward or the reason. An event SHALL leave the outbox 7 days after it was sent, because it holds the id of the owner.

#### Scenario: Shop events: One per change
- **WHEN** a shop is opened, changed, closed, suspended and erased
- **THEN** there are 4 `ShopChanged` with rising versions and 1 `ShopErased`
- **VERIFIED BY**: `contexts/shop/shop/internal/events/envelope_test.go` `TestEveryChangeIsAnnouncedOnce`

#### Scenario: Shop events: No personal data
- **WHEN** the fields of both messages are listed
- **THEN** none is a name, a ward or a reason, and an unknown field fails the test
- **VERIFIED BY**: `contexts/shop/shop/internal/events/envelope_test.go` `TestShopEventsHoldNoPersonalData`

#### Scenario: Shop events: Sent ones are not kept
- **WHEN** the service runs with one event sent 8 days ago and one sent 6 days ago
- **THEN** only the second is still in the outbox
- **VERIFIED BY**: `contexts/shop/shop/internal/app/outbox_purge_test.go` `TestSentEventsLeaveTheOutbox`

### Requirement: An erasure removes the shop and its images

On `UserErased` THE SYSTEM SHALL in one transaction under the lock of the owner store a hash of the owner id, delete the shop, write `ShopErased` and store the shop id as an open image deletion. `CreateShop` and `GetShopImageUploadUrl` SHALL take the same lock and refuse an erased owner with `PERMISSION_DENIED`; after the erasure has removed the shop, `GetShopImageUploadUrl` answers `NOT_FOUND`. A worker SHALL delete every object below `<shop_id>/` at once and again after the last signed upload link has expired, and SHALL repeat a failed deletion until it succeeds; only then SHALL the row go away. An event SHALL NOT be skipped while the database is down. Hashes SHALL be deleted after 14 days. No log line and no storage error SHALL hold the id of a shop or the key of an object; a log line holds a fingerprint.

#### Scenario: Shop erasure: Shop and banner are gone
- **WHEN** the owner of a shop with a banner is erased
- **THEN** the shop is not found and the banner answers 404
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestAnErasureRemovesTheShopAndItsImages`

#### Scenario: Shop erasure: An upload after the erasure
- **WHEN** a link that was signed before is used after the erasure
- **THEN** the second pass deletes the object
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestALateUploadIsDeletedToo`

#### Scenario: Shop erasure: Storage is down
- **WHEN** storage fails three times
- **THEN** the open deletion stays and the fourth pass finishes it
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestAnImageDeletionIsRepeated`

#### Scenario: Shop erasure: The database is down
- **WHEN** the database is away for longer than the usual retry time when the event arrives
- **THEN** the event is handled when it is back, and no record is in the dead letters
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_kafka_test.go` `TestAnErasureWaitsForTheDatabase`

#### Scenario: Shop erasure: Create at the same moment
- **WHEN** 20 creates and the erasure of the owner run at the same time
- **THEN** no shop is left, and a later create is `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/shop/shop/internal/store/erasure_pg_test.go` `TestACreateNeverOutlivesTheErasure`

#### Scenario: Shop erasure: Logs hold no id of the shop
- **WHEN** an image deletion fails
- **THEN** the warning holds a fingerprint of the shop id and not the id
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestAFailedImageDeletionLogsNoShopID`

#### Scenario: Shop erasure: Storage errors name no object
- **WHEN** storage refuses or drops a listing or a deletion
- **THEN** the error names the method or action, the bucket and the cause, and no key, prefix or signature
- **VERIFIED BY**: `contexts/shop/shop/internal/objects/endpoint_test.go` `TestAStorageErrorCarriesNoSignature`

#### Scenario: Shop erasure: An upload link while the erasure runs
- **WHEN** the marker of the erased owner is stored and the shop row still exists, and again after the erasure has removed the shop
- **THEN** the first request for a link is `PERMISSION_DENIED`, the second `NOT_FOUND`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/upload_test.go` `TestAnErasedOwnerGetsNoUploadLink`

#### Scenario: Shop erasure: Hashes are kept for 14 days
- **WHEN** the worker runs 13 days and 15 days after an erasure
- **THEN** the hash and the event id are kept at 13 days and deleted at 15
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestHashesAreKeptFor14Days`

### Requirement: A banner is uploaded with a signed link

`GetShopImageUploadUrl` SHALL need the owner of the shop and SHALL sign one upload to `<shop_id>/<uuid>.<ext>` in the bucket `shop-images` for 15 minutes, with type (JPEG, PNG, WebP) and size (1 byte to 10 MiB) in the signature. The bucket SHALL allow anonymous reads of objects and no listing.

#### Scenario: Banner: Upload and show
- **WHEN** the owner uploads a PNG with the link and sets the key
- **THEN** `banner_url` answers 200 without a token
- **VERIFIED BY**: `contexts/shop/shop/internal/events/erasure_test.go` `TestAnErasureRemovesTheShopAndItsImages`

#### Scenario: Banner: Wrong type or size
- **WHEN** an SVG, 0 bytes and 10 MiB plus 1 are asked for
- **THEN** each fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/shop/shop/internal/rpc/upload_test.go` `TestTheUploadLinkHasLimits`

#### Scenario: Banner: The bucket
- **WHEN** the policies of compose and of the cluster are read
- **THEN** both allow only `s3:GetObject` on `shop-images`
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_the_image_buckets_allow_only_reads`

### Requirement: All shops can be announced again

The command `shop resend` SHALL write one `ShopChanged` with the present values and a new event id for every shop, in the order of the shop id, in batches, through the outbox. It SHALL change no shop and no version. It SHALL print the number of shops.

#### Scenario: Resend: An empty copy is filled
- **WHEN** 250 shops were announced before and the command runs twice
- **THEN** each run writes 250 new outbox rows, and versions and times of change are unchanged
- **VERIFIED BY**: `contexts/shop/shop/internal/store/resend_pg_test.go` `TestEveryShopIsAnnouncedAgain`

#### Scenario: Resend: A shop that changes meanwhile
- **WHEN** a shop is changed while the command runs
- **THEN** the last event of the shop on the topic carries its newest version
- **VERIFIED BY**: `contexts/shop/shop/internal/store/resend_pg_test.go` `TestAChangeDuringTheResendWins`

#### Scenario: Resend: Unknown command
- **WHEN** the program is started with an unknown command
- **THEN** it ends with an error and serves nothing
- **VERIFIED BY**: `contexts/shop/shop/internal/app/resend_test.go` `TestAnUnknownCommandIsRefused`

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
