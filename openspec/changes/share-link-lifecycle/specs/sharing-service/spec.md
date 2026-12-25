## ADDED Requirements

### Requirement: A share link is stored once per creator, target and utm

`CreateShareLink` SHALL return the stored link when the same creator already shared the same target with the same `utm` pairs, in any order of the pairs, and SHALL count that as a use of the link. Visitors without a principal SHALL share one link per target and `utm`. The service SHALL compute the key of a link as a hash over the creator, the target type, the target id and the sorted `utm` pairs, each with its length in front, so that two different links never give one text. The database SHALL keep the key unique, also for parallel calls. A collision of the short code SHALL still be retried with a new code. `UserErased` SHALL clear the key together with `created_by`, so that no hash of the user id stays.

#### Scenario: Share link lifecycle: Sharing twice gives one link
- **WHEN** a user shares one listing twice with the `utm` pairs in another order, 20 times in parallel, and once with another `utm` value
- **THEN** all calls but the last return one short code, the last returns a second one, and the table holds two rows
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_lifecycle_pg_test.go` `TestSharingTwiceGivesOneLink`

#### Scenario: Share link lifecycle: Different links have different keys
- **WHEN** links differ in the creator, the target type, the target id, or only in where one `utm` text ends and the next begins
- **THEN** each has its own key, and equal links have the same key
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink/dedupe_test.go` `TestDifferentLinksHaveDifferentKeys`

#### Scenario: Share link lifecycle: A code collision does not return the link of another
- **WHEN** a new link gets a short code that another link has
- **THEN** the call stores the link under a new code and the other link is unchanged
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_lifecycle_pg_test.go` `TestACodeCollisionIsNotMistakenForTheSameLink`

#### Scenario: Share link lifecycle: Erasure removes the key of the user
- **WHEN** a user and a visitor shared the same target and the user is erased
- **THEN** the link of the user has no creator and no key, both links resolve, and a visitor who shares again gets the link of the visitor
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_lifecycle_pg_test.go` `TestErasureRemovesTheKeyOfTheUser`

### Requirement: Unused share links without an owner end

`ResolveShareLink` and a repeated `CreateShareLink` SHALL store the time of the use. A daily job SHALL delete the links whose `created_by` is empty and that were not used for 180 days, links of erased users included. It SHALL NOT delete a link with an owner, nor a link of the type `referral`, because invites were already sent.

#### Scenario: Share link lifecycle: Only unused links without an owner are deleted
- **WHEN** the job runs over links that were used 181 and 179 days ago, with and without an owner, and a `referral` link without an owner that was never used
- **THEN** only the link without an owner that was used 181 days ago is deleted, and no scan of a link in use fails
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_lifecycle_pg_test.go` `TestOnlyUnusedLinksWithoutAnOwnerAreDeleted`

#### Scenario: Share link lifecycle: A use keeps the link
- **WHEN** a link without an owner that was used 181 days ago is resolved, and another one is shared again, and the job runs
- **THEN** both links still resolve
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_lifecycle_pg_test.go` `TestAUseKeepsTheLink`

#### Scenario: Share link lifecycle: The job runs with the service
- **WHEN** `referral` starts over a table with an expired link
- **THEN** the link is gone without a call
- **VERIFIED BY**: `contexts/growth/referral/internal/app/share_link_purge_test.go` `TestTheServiceDeletesExpiredShareLinks`

### Requirement: Owners list and delete their share links

`SharingService` SHALL offer `ListMyShareLinks(page)`, which returns the links of the caller, newest first, with target, clicks and creation time, and `DeleteShareLink(short_code)`. Both SHALL need a signed-in caller, else `UNAUTHENTICATED`. An unknown code and a code of another user SHALL give the same `NOT_FOUND`. A link of the type `referral` SHALL be refused with `FAILED_PRECONDITION`. A deleted code SHALL NOT resolve any more.

#### Scenario: Share link lifecycle: A user sees only the own links
- **WHEN** a user with three links, a user without links and an anonymous caller list their links
- **THEN** the first gets three links over two pages, newest first, the second gets none, and the third gets `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/sharing_owner_test.go` `TestAUserSeesOnlyTheOwnLinks`

#### Scenario: Share link lifecycle: Only the owner deletes a link
- **WHEN** another user, an anonymous caller and the owner delete a link, and the owner deletes it again
- **THEN** they get `NOT_FOUND`, `UNAUTHENTICATED`, success and `NOT_FOUND`, and the code resolves until the owner deleted it
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/sharing_owner_test.go` `TestOnlyTheOwnerDeletesALink`

#### Scenario: Share link lifecycle: An invite link is not deleted
- **WHEN** the owner deletes a link of the type `referral`, and another user tries the same
- **THEN** the owner gets `FAILED_PRECONDITION`, the other `NOT_FOUND`, and the invite still resolves
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/sharing_owner_test.go` `TestAnInviteLinkIsNotDeleted`

#### Scenario: Share link lifecycle: Share, delete and invite end to end
- **WHEN** a buyer shares a listing twice through the gateway, deletes the link, and opens the short address of the link and of the own invite
- **THEN** both shares gave one code, the deleted code answers `not_found` and leads to the home page, and the invite still leads to the sign-up
