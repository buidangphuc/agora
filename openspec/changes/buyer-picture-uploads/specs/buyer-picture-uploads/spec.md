## ADDED Requirements

### Requirement: Upload addresses

`CreatePictureUpload` SHALL answer a caller with `engagement:write` a signed address for one JPEG, PNG or WebP of at most 5 MiB, SHALL keep at most 30 addresses per user that no posted review or dispute uses and the sweep has not removed, and the address SHALL write its object once.

#### Scenario: Picture uploads: A buyer gets an upload address
- **WHEN** engagement:write callers ask for an address
- **THEN** it is signed for the bucket of the purpose and the key holds no user id, and a caller without the scope gets PERMISSION_DENIED
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestAPictureUploadIsSignedIntoTheBucketOfItsPurpose`, `contexts/community/engagement/internal/objects/minio_test.go` `TestSignedAndPublicAddressesNameTheBucketAndThePublicHost`

#### Scenario: Picture uploads: Type, size and number are limited
- **WHEN** a caller asks for a GIF, for more than 5 MiB or for a 31st address that is not swept
- **THEN** each is refused with its reason
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_test.go` `TestCreatePictureUploadAnswersAnAddressOrSaysWhy`, `contexts/community/engagement/internal/engagement/pictures_test.go` `TestAPictureUploadIsRefusedForTypeSizePurposeAndCap`

#### Scenario: Picture uploads: An address writes once
- **WHEN** an upload address is signed
- **THEN** it signs the header If-None-Match, so that the store refuses a second write of the object
- **VERIFIED BY**: `contexts/community/engagement/internal/objects/minio_test.go` `TestSignedAndPublicAddressesNameTheBucketAndThePublicHost`

### Requirement: Only an own uploaded key is accepted

`CreateReview` and `CreateDispute` SHALL accept at most 5 keys, each given to the caller for that purpose, whose object exists with the type and size asked for, no later than 30 minutes after the address expired.

#### Scenario: Picture uploads: A key needs its owner, purpose and object
- **WHEN** a key is sent by another user, for another purpose, without an object or with an object that differs
- **THEN** it is refused with its reason, and no money is held for a dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestAKeyIsAcceptedOnlyFromItsOwnerForItsPurposeOnceTheObjectIsThere`, `contexts/community/engagement/internal/rpc/pictures_test.go` `TestADisputeTakesOnlyTheCallersEvidenceAndHoldsNoMoneyOtherwise`

#### Scenario: Picture uploads: A late key is refused
- **WHEN** a key is sent more than 30 minutes after its address expired
- **THEN** it is refused as not uploaded
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestAKeyThatNoFormAttachedInTimeIsRefused`

### Requirement: Pictures that nothing holds are removed

A periodic sweep SHALL delete the object and then the grant of every address that expired an hour ago and that no review or dispute holds, and only the grant of one that is held.

#### Scenario: Picture uploads: The sweep removes abandoned uploads
- **WHEN** the sweep runs after uploads expired
- **THEN** unheld objects are deleted, held ones stay, and a failed deletion is tried again
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestTheSweepRemovesExpiredUploadsAndKeepsAttachedPictures`, `contexts/community/engagement/internal/store/uploads_pg_test.go` `TestPictureUploadsAreCappedReadByOwnerAndForgottenOnErasure`

### Requirement: Pictures are read by their bucket rules

Review pictures SHALL be readable by object with no listing of the bucket. Dispute evidence SHALL be private and read through signed links by the claimant and `dispute.view`, never by the seller.

#### Scenario: Picture uploads: A review shows its pictures
- **WHEN** a review with pictures is read
- **THEN** it carries the public address of each key
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_test.go` `TestAReviewCarriesThePublicAddressOfItsPictures`

#### Scenario: Picture uploads: Evidence links are for the claimant and staff
- **WHEN** the claimant, a dispute.view holder and the seller read a dispute
- **THEN** the first two get signed links and the seller, not being allowed the pictures, gets none
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_test.go` `TestEvidenceLinksGoToTheClaimantAndStaffAndNeverToTheSeller`

#### Scenario: Picture uploads: Review pictures are read by object and evidence is private
- **WHEN** the policies of compose and of the cluster are read
- **THEN** review-pictures allows only s3:GetObject and no listing, and dispute-evidence is encrypted and not readable without a signed link
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_review_pictures_are_read_by_object_and_evidence_is_private`

### Requirement: Erasure removes pictures

Erasing an account SHALL delete the objects whose keys it empties and its uploads that no review holds, and SHALL keep their grants without the user id for the sweep.

#### Scenario: Picture uploads: Erasure deletes the objects
- **WHEN** an account that uploaded pictures is erased
- **THEN** its evidence and unused uploads are deleted before the keys are emptied and pictures of reviews stay, a grant that is live at erasure is still swept, and when a deletion fails nothing is emptied and the event is retried
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestErasingAnAccountDeletesItsObjectsBeforeItsKeys`, `contexts/community/engagement/internal/store/uploads_pg_test.go` `TestPictureUploadsAreCappedReadByOwnerAndForgottenOnErasure`
