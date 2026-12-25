## Why

An upload URL stays valid for 15 minutes, also after the submission. A seller can submit a good document and then PUT another file
of the same type and size to the same URL. The admin opens and approves the new file, or approves a file that nobody looked at.

## What Changes

- The submission stores the ETag of every document (`kyc_documents.etag`, migration `0002_document_etag`).
- `GetKycDocumentUrl` and an approval read the ETag again. A missing object or another ETag answers `FAILED_PRECONDITION` with
  reason `DOCUMENT_CHANGED`. An unreachable storage refuses the approval. A rejection stays possible in every case.
- The KYC queue of the admin app shows the change and offers only the rejection.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `kyc-documents`: a review is about the files that were submitted.
- `admin-kyc-queue-ui`: the queue shows that a document changed.

## Impact

`contexts/identity/verification` (objects, store, review), `apps/admin` (KYC queue), comments in `verification.proto`. No new RPC,
field or setting.

## Non-goals

Copies or object versions of the documents: they add storage and one more thing to erase.

## Non-functional requirements

- Opening a document costs one more HEAD request. An approval costs two per document, at most six.
- The ETag is the same on every read of an unchanged object under the encryption of the bucket (SSE-S3), proven on a real MinIO.

## Data classification

`etag` is a digest of an identity document. It lives in the row of the document, never leaves the service and is not logged. The row
and its ETag are deleted with the user (`UserErased`).

## Threat model

- Asset: the decision of the reviewer, which opens payouts for the seller.
- Abuse: a seller swaps the file after the submission. The second read finds it, before the link is issued and before the approval
  is stored.
- Abuse: a seller swaps the file between that check and the download of the reviewer, at most 15 minutes after the upload URL was
  issued. The check at the approval finds it.
- Residual risk: with SSE-S3 the ETag of a single PUT is an MD5 digest. A seller who builds two files of the same size and the same
  MD5 passes the check. Closing it needs copies, versions or an own SHA-256 of the content.
- Residual risk: a file that is swapped and swapped back between two checks is not noticed.

## Rollout and rollback

The migration adds a column with an empty default. A pending submission from before the change cannot be approved, because an empty
ETag matches nothing: the admin rejects it and the seller submits again. The down migration drops the column.
