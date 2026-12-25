## ADDED Requirements

### Requirement: A review is about the files that were submitted

`SubmitKyc` SHALL store for every document the ETag that the object storage reports for it, and SHALL fail when the storage
reports none. `GetKycDocumentUrl`, after its audit event, and an approval through `ReviewKyc` SHALL read the ETag of the stored
objects again. When an object is missing or has another ETag, the call SHALL fail `FAILED_PRECONDITION` with an `ErrorInfo`
reason `DOCUMENT_CHANGED` and domain `verification`. An approval SHALL check every document before the audit event is written and
again before the decision is stored, and SHALL fail when the storage does not answer. A rejection SHALL NOT depend on the storage.

#### Scenario: A document replaced after the submission cannot be approved
- **WHEN** a seller uploads another file of the same type and size through the first upload URL after `SubmitKyc`, and an admin then opens the document and approves the submission
- **THEN** both calls fail `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED`, no URL is returned, the submission stays `PENDING`, no `kyc.review` event is written, and the admin can still reject it
- **VERIFIED BY**: `e2e/tests/e2e/features/verification/kyc_documents.feature` `A document replaced after the submission cannot be approved`; `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestReplacedDocumentCanOnlyBeRejected`

#### Scenario: A missing document cannot be approved
- **WHEN** the stored object of a pending submission no longer exists and an admin opens it and approves the submission
- **THEN** both calls fail `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED`, and a rejection succeeds
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestMissingDocumentCanOnlyBeRejected`

#### Scenario: One changed document of three refuses the approval
- **WHEN** the third document of a submission was replaced and an admin opens all three and approves
- **THEN** the first two open, the third fails with reason `DOCUMENT_CHANGED`, and so does the approval
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestOneReplacedDocumentOfThreeRefusesTheApproval`

#### Scenario: A document replaced while the approval is running is not approved
- **WHEN** a document is replaced after the first check and before the decision is stored
- **THEN** the approval fails with reason `DOCUMENT_CHANGED` and the submission stays `PENDING`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestDocumentReplacedWhileTheAuditIsWrittenIsNotApproved`

#### Scenario: An unreachable storage refuses the approval and not the rejection
- **WHEN** the object storage does not answer and an admin approves, and then rejects, a pending submission
- **THEN** the approval fails `INTERNAL` with no `kyc.review` event, and the rejection succeeds
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestStorageOutageRefusesTheApprovalAndNotTheRejection`

#### Scenario: A document without an ETag is not accepted
- **WHEN** the storage reports no ETag for an uploaded document and the seller submits it
- **THEN** `SubmitKyc` fails, no submission exists and the uploaded document is kept
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/document_changed_test.go` `TestDocumentWithoutAnETagIsNotAccepted`

#### Scenario: The ETag of an encrypted object changes only with its content
- **WHEN** an object in the bucket that the compose init job encrypts is read several times and then replaced by one of the same type and size through the same upload URL
- **THEN** every read before the replacement reports the same non-empty ETag, and the replaced object reports another one
- **VERIFIED BY**: `contexts/identity/verification/internal/objects/compose_init_test.go` `TestETagIsStableUntilTheEncryptedObjectIsReplaced`

#### Scenario: Each document keeps its own ETag
- **WHEN** a submission with two documents is stored
- **THEN** each document row holds the ETag that was read for its object, and a document stored before this change holds an empty one that matches no object
- **VERIFIED BY**: `contexts/identity/verification/internal/store/document_etag_pg_test.go` `TestSubmitStoresTheETagOfEachDocument`; `contexts/identity/verification/internal/store/document_etag_pg_test.go` `TestDocumentETagMigrationGoesDownAndUpWithStoredDocuments`
