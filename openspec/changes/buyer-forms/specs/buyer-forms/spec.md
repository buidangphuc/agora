## ADDED Requirements

### Requirement: A buyer uploads pictures in the form

The review form and the dispute form SHALL upload each picked picture through one client: an address of `CreatePictureUpload` for the purpose of the form, then a `PUT` with the type of the file and `If-None-Match: *`. Each picture SHALL show its progress, SHALL offer a retry after a failure and SHALL be removable, within the limits of `FIELD_LIMITS`. The form SHALL send the keys and SHALL send nothing while a picture is uploading.

#### Scenario: Buyer pictures: A picture goes to its signed address
- **WHEN** a buyer picks a picture
- **THEN** an address of the purpose of the form is asked for, the file is put there with its type and `If-None-Match: *`, and its key is kept
- **VERIFIED BY**: `apps/buyer/src/lib/upload/pictures.test.ts` `puts the file with its type and If-None-Match and answers the key`, `apps/buyer/src/lib/upload/actions.test.ts` `asks for an address of %s`

#### Scenario: Buyer pictures: Progress, retry and removal
- **WHEN** an upload runs, fails, or a picture is removed
- **THEN** the percent is shown, "Thử lại" uploads it again and a removed picture sends no key
- **VERIFIED BY**: `apps/buyer/src/lib/upload/pictures.test.ts` `reports the percent sent`, `apps/buyer/src/components/PictureField.test.tsx` `offers a retry after a failed upload`, `uploads, reports the keys and drops a removed picture`

#### Scenario: Buyer pictures: A refused address says why
- **WHEN** `CreatePictureUpload` refuses the picture
- **THEN** the field shows the words of the refusal and nothing is put into the store
- **VERIFIED BY**: `apps/buyer/src/components/PictureField.test.tsx` `shows the words of a refused grant`, `apps/buyer/src/lib/upload/pictures.test.ts` `gives the words of a refused grant and puts nothing`

#### Scenario: Buyer pictures: A review sends its keys
- **WHEN** a buyer sends a review with a picture, or while a picture is still uploading
- **THEN** the review carries the key, and in the second case nothing is sent
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `sends the keys of the uploaded pictures`, `does not send while a picture is still uploading`

#### Scenario: Buyer pictures: A dispute sends its code and evidence
- **WHEN** a buyer sends a dispute with a code and a picture, or while a picture is still uploading
- **THEN** the dispute carries the code and the key, and in the second case nothing is sent
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `sends a code without a note and the keys of the evidence`, `does not send while evidence is still uploading`

### Requirement: Pictures are shown to the people who may see them

The product page SHALL show the pictures of a review by the addresses of `media_links`, and the dispute of the buyer SHALL show the reason of its code and the evidence by the signed addresses of `evidence_links`.

#### Scenario: Buyer pictures: A review shows the links of the store
- **WHEN** a review with keys and links is read
- **THEN** the pictures have the links, and a key without a link draws nothing
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/reviews.test.ts` `shows the links of the store and not the keys`

#### Scenario: Buyer pictures: A dispute shows its reason and evidence
- **WHEN** the buyer reads a dispute with a code and evidence
- **THEN** the entry names the reason and shows each picture with a link to it
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/disputes.test.ts` `reads the reason code and the evidence links of a dispute`, `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `shows the reason of the code and the pictures of the evidence`

### Requirement: The browser may reach the store

The policy of the buyer app SHALL allow the public origin of the store for `connect-src` and `img-src` in compose, dev and staging, and the store SHALL answer the cross-origin upload of the app.

#### Scenario: Buyer pictures: The store is in the policy and answers the app
- **WHEN** the policy and the settings of compose, dev and staging are read
- **THEN** the store of engagement is the origin that the policy allows, and no setting narrows the origins that the store answers, and the check fails for one that does
- **VERIFIED BY**: `apps/buyer/next.config.test.ts` `is allowed for uploads and pictures in %s`, `infra/gitops/tests/test_stores_chart.py` `test_browsers_upload_to_the_store_that_the_buyer_app_allows`
