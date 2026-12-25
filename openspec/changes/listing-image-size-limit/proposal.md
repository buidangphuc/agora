## Why

`GetImageUploadUrl` signs the type of an image and not its size. Anyone with `listing.write` can PUT a file of any length to the
URL and fill the public bucket. The 10 MB check exists only in the browser.

## What Changes

- `GetImageUploadUrlRequest` gains `size_bytes`. `listing` accepts 1 byte to 10 MB (10485760 bytes) and answers
  `INVALID_ARGUMENT` otherwise. **BREAKING**: a request without a size gets no URL.
- The URL signs `content-length` next to `content-type` and `host`, so storage refuses every other length.
- The seller app sends the size for listing images and for the shop banner. The forms and the server action check it with one
  shared rule before they ask for a URL.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `listing-image-upload`: the size of an image is announced, bounded and signed.
- `seller-shop-customisation-ui`: the banner upload sends the size and refuses an empty file.
- `ui-seller`: the listing form refuses an image outside the limit before any request.

## Impact

`contracts/platform/listing/v1`, `contexts/catalog/listing` (objects, rpc), `apps/seller` (listing form, shop banner). The gateway
forwards the request as it is. No migration and no new setting.

## Non-goals

A quota for images per seller, a content scan, and removal of images that no listing uses.

## Non-functional requirements

- One image takes at most 10 MB in the bucket. The check costs no extra request.
- The limit is enforced by the service and by the storage, proven on a real MinIO.

## Data classification

`size_bytes` is not personal data. It is not stored or logged.

## Threat model

- Asset: the space of the public image bucket and the traffic of the buyers who load the images.
- Abuse: a seller announces a small image and sends a large file, or sends it without a length. The signature does not match and
  storage stores nothing.
- Abuse: a caller skips the seller app and announces a wrong size. The service refuses it.
- Residual risk: a seller can ask for many URLs and store many images of 10 MB. Only the general rate limit of the gateway slows
  this down.
- Residual risk: the announced type is not compared with the content of the file.

## Rollout and rollback

The service and the seller app go out together: an older app sends no size and gets no URL. The rollback is the previous version of
both. Images that are already stored stay as they are.
