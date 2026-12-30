## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Shops of today can be imported by listing only

**Reason**: The command that called it is gone; every seller with products has a shop.
**Migration**: A seller opens a shop with `ShopService.CreateShop`.
