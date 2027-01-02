# buyer-picture-uploads Specification

## Purpose
Defines how a buyer uploads pictures of a review or a dispute, who may read them, where the pictures of a hidden review go, and when a picture is deleted.

## Requirements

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

`CreateReview` and `CreateDispute` SHALL accept at most 5 keys, each given to the caller for that purpose and, for a review, held by no other review, whose object exists with the type and size asked for, no later than 30 minutes after the address expired.

#### Scenario: Picture uploads: A key needs its owner, purpose and object
- **WHEN** a key is sent by another user, for another purpose, without an object, with an object that differs or, for a review, when another review holds it
- **THEN** it is refused with its reason, and no money is held for a dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestAKeyIsAcceptedOnlyFromItsOwnerForItsPurposeOnceTheObjectIsThere`, `contexts/community/engagement/internal/rpc/pictures_test.go` `TestADisputeTakesOnlyTheCallersEvidenceAndHoldsNoMoneyOtherwise`, `contexts/community/engagement/internal/rpc/pictures_hidden_test.go` `TestAHiddenReviewMovesItsPicturesAndStaffReadThemThroughSignedLinks`, `contexts/community/engagement/internal/store/picture_moves_pg_test.go` `TestOneOfTwoReviewsThatTakeAKeyAtOnceGetsIt`, `contexts/community/engagement/internal/store/picture_moves_pg_test.go` `TestTheHoldersOfAPictureAreFoundThroughTheIndex`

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

Pictures of shown reviews SHALL be readable by object with no listing of the bucket; those of hidden reviews SHALL be private. Dispute evidence SHALL be private and read through signed links by the claimant and `dispute.view`, never by the seller. A signed read link, of evidence or of a hidden review, SHALL ask the store to answer `Cache-Control: no-store`, and a page that shows it SHALL replace the picture with a button that reads the page again when the link has ended.

#### Scenario: Picture uploads: A review shows its pictures
- **WHEN** a review whose pictures are public is read
- **THEN** it carries the public address of each key
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_test.go` `TestAReviewCarriesThePublicAddressOfItsPictures`

#### Scenario: Picture uploads: Evidence links are for the claimant and staff
- **WHEN** the claimant, a dispute.view holder and the seller read a dispute
- **THEN** the first two get signed links and the seller, not being allowed the pictures, gets none
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_test.go` `TestEvidenceLinksGoToTheClaimantAndStaffAndNeverToTheSeller`

#### Scenario: Picture uploads: Review pictures are read by object and evidence is private
- **WHEN** the policies of compose and of the cluster are read
- **THEN** review-pictures allows only s3:GetObject and no listing, and dispute-evidence and hidden-pictures are encrypted and not readable without a signed link
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_review_pictures_are_read_by_object_and_evidence_is_private`

#### Scenario: Picture uploads: A signed picture is not stored
- **WHEN** a signed read link is made
- **THEN** it asks the store to answer `no-store`
- **VERIFIED BY**: `contexts/community/engagement/internal/objects/minio_test.go` `TestSignedAndPublicAddressesNameTheBucketAndThePublicHost`

#### Scenario: Picture uploads: A page does not keep a picture whose link has ended
- **WHEN** the signed link of a shown picture ends, or the store no longer answers it
- **THEN** the picture is replaced by a button that reads the page again, and a public picture stays
- **VERIFIED BY**: `packages/web/ui/src/adapters/ExpiringLink.test.tsx` `removes a signed picture when its link ends and asks for a new one`, `packages/web/ui/src/adapters/ExpiringLink.test.tsx` `removes a signed picture that the store no longer answers`, `packages/web/ui/src/adapters/ExpiringLink.test.tsx` `keeps a public picture`, `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `removes a picture of the evidence when its link has ended`, `apps/admin/src/features/blockingDecisions.test.tsx` `removes a picture of the evidence on the staff page when its link has ended`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `removes the link of a hidden picture when it has ended`

### Requirement: Pictures of a hidden review are private

Hiding a review SHALL move its pictures to a private, encrypted bucket and showing it SHALL move them back. The database SHALL decide where they belong and keep where they are, a move that fails SHALL NOT undo the decision, and no step SHALL delete the only copy.

#### Scenario: Picture uploads: Hiding a review moves its pictures
- **WHEN** a review with pictures is hidden, and later shown again
- **THEN** each object is copied to the private bucket and the public one is deleted before the review is recorded as private, and showing copies back before the private one is deleted
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestHidingAReviewMovesItsPicturesAndShowingMovesThemBack`, `contexts/community/engagement/internal/objects/minio_test.go` `TestCopyAsksTheStoreToCopyFromTheOtherBucket`

#### Scenario: Picture uploads: A move that stops is finished
- **WHEN** the store fails at any step of a move, or the decision of staff turns round before it ends
- **THEN** the hide or show stays, a copy of each object is kept, the review stays marked as unfinished and a job that runs every minute finishes the move; a missing bucket is a fault and not a missing picture; a hide or show waits at most 2 seconds for the store; two moves of one review do not run at once
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestAMoveThatFailsAtAnyStepKeepsACopyAndIsRepeated`, `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestTheJobMovesEveryReviewWhosePicturesAreElsewhere`, `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestAMissingDestinationBucketKeepsTheOnlyCopy`, `contexts/community/engagement/internal/objects/minio_test.go` `TestCopyAsksTheStoreToCopyFromTheOtherBucket`, `contexts/community/engagement/internal/rpc/pictures_hidden_test.go` `TestAStoreThatDoesNotAnswerDoesNotHoldUpAHide`, `contexts/community/engagement/internal/store/picture_moves_pg_test.go` `TestReviewPictureLocationsAreReadLockedAndListedWhenTheyDiffer`

#### Scenario: Picture uploads: A new upload does not replace a hidden picture
- **WHEN** the owner writes the public key again with an address that still lives, after the review was hidden
- **THEN** the private original is not overwritten, showing restores it, and the sweep of the expired grant deletes the new public object; a grant whose review is not moved yet is kept
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestAPrivateCopyIsNotOverwrittenByANewUploadUnderItsKey`, `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestTheSweepDeletesANewUploadUnderTheKeyOfAPrivatePicture`

#### Scenario: Picture uploads: Staff read hidden pictures through signed links
- **WHEN** ListHiddenReviews and ListReviews are read around a hide and a show
- **THEN** staff get signed links of 5 minutes for private pictures and none while the move is not finished, a shown review carries no link until its pictures are public, and no signed link is logged
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/pictures_hidden_test.go` `TestAHiddenReviewMovesItsPicturesAndStaffReadThemThroughSignedLinks`

### Requirement: Erasure removes pictures

Erasing an account SHALL delete the objects whose keys it empties and its uploads that no review holds, in every bucket that can hold them, and SHALL keep their grants without the user id for the sweep.

#### Scenario: Picture uploads: Erasure deletes the objects
- **WHEN** an account that uploaded pictures is erased
- **THEN** its evidence and unused uploads are deleted before the keys are emptied and pictures of reviews stay, a grant that is live at erasure is still swept, and when a deletion fails nothing is emptied and the event is retried
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/pictures_test.go` `TestErasingAnAccountDeletesItsObjectsBeforeItsKeys`, `contexts/community/engagement/internal/engagement/picture_moves_test.go` `TestErasureDeletesAnUnusedReviewPictureFromBothBuckets`, `contexts/community/engagement/internal/store/uploads_pg_test.go` `TestPictureUploadsAreCappedReadByOwnerAndForgottenOnErasure`
