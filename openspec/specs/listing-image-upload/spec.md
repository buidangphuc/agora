# listing-image-upload Specification

## Purpose
Defines which image types `listing` signs upload URLs for and how the signed URL binds the content type.

## Requirements

### Requirement: Image upload URLs sign the content type from an allow-list

`ListingService.GetImageUploadUrl` SHALL accept only the content types `image/jpeg`, `image/png`, `image/webp` and `image/gif` and fail `INVALID_ARGUMENT` for any other value including an empty one, without returning a URL. The object key extension SHALL be derived from the content type (`.jpg`, `.png`, `.webp`, `.gif`) and the extension of the client's `filename` SHALL be ignored. The presigned URL SHALL sign the `content-type` header (`X-Amz-SignedHeaders` `content-type;host`) so storage refuses a PUT with a different content type. The URL SHALL stay valid 900 seconds and the call SHALL still require the `listing.write` scope. No size limit is part of this requirement.

#### Scenario: An allowed content type gets a URL that binds it
- **WHEN** a seller calls `GetImageUploadUrl` with `image/png` and filename `a.png`
- **THEN** the key ends in `.png`, the URL query has `X-Amz-SignedHeaders` `content-type;host`, and a PUT of a PNG with `Content-Type: image/png` to `upload_url` returns 2xx
- **VERIFIED BY**: `listing` `internal/objects` `TestPresignedUploadSignsContentType`

#### Scenario: A PUT with another content type is refused by storage
- **WHEN** the seller PUTs to that `upload_url` with `Content-Type: text/html`
- **THEN** storage refuses with 403 and no object exists under the key
- **VERIFIED BY**: `contexts/catalog/listing/internal/objects/storage_test.go` `TestPresignedUploadSignsContentType`; `contexts/catalog/listing/internal/objects/storage_integration_test.go` `TestStorageRefusesAnotherContentType`

#### Scenario: The filename extension cannot choose the stored type
- **WHEN** a seller calls `GetImageUploadUrl` with `image/png` and filename `x.html`
- **THEN** the key ends in `.png`
- **VERIFIED BY**: `listing` `internal/objects` `TestPresignedUploadIgnoresClientExtension`

#### Scenario: A content type outside the list is refused
- **WHEN** a seller calls `GetImageUploadUrl` with `image/svg+xml`, with `text/html`, and with an empty content type
- **THEN** each call fails `INVALID_ARGUMENT` and returns no `upload_url`
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetImageUploadUrl_DisallowedContentType`

#### Scenario: Every allowed type is accepted
- **WHEN** a seller calls `GetImageUploadUrl` with each of `image/jpeg`, `image/png`, `image/webp` and `image/gif`
- **THEN** each succeeds with the matching extension
- **VERIFIED BY**: `listing` `internal/objects` `TestPresignedUploadAllowListExtensions`

#### Scenario: A caller without the write scope is denied
- **WHEN** a user without `listing.write` calls `GetImageUploadUrl`
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetImageUploadUrl_RequiresWriteScope`
