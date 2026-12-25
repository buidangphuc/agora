## ADDED Requirements

### Requirement: The listing form checks and announces the size of an image

Choosing an image in the listing form SHALL request an upload URL with the type, the size in bytes and the name of the file. An image
above 10 MB SHALL show "Kích thước file không vượt quá 10MB." and an empty file "File ảnh không có dữ liệu.", and neither SHALL cause
a request. The server action SHALL apply the same rule before it calls the gateway.

#### Scenario: Listing form: An image is requested with its size
- **WHEN** a seller picks a valid image in the listing form
- **THEN** the action gets its type, size and name, and `GetImageUploadUrl` is called with `size_bytes` equal to the size of the file
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `upload PUT carries the requested content type`; `apps/seller/src/features/listing/actions.test.ts` `returns the presigned fields on success`; `apps/seller/src/lib/gateway/listings.contract.test.ts` `getImageUploadUrl announces the type and the size of the image`

#### Scenario: Listing form: An image outside the limit is refused before any request
- **WHEN** a seller picks an image of 10 MB + 1 byte, then an empty one, or the server action is called with such a size
- **THEN** the matching error is shown and no upload URL is requested
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `an image above 10 MB or without content asks for no upload URL`; `apps/seller/src/features/listing/actions.test.ts` `an image above 10 MB or without content gets no upload URL`
