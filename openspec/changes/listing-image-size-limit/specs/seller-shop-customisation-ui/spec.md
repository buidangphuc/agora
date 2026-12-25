## MODIFIED Requirements

### Requirement: The banner is uploaded through the listing image bucket

Choosing a banner file SHALL, before any request, accept only `image/jpeg`, `image/png` or `image/webp` of 1 byte to 10 MB. An accepted file SHALL be uploaded by `getUploadUrlAction` (`GetImageUploadUrl` with the type and the size of the file) and a browser PUT to the returned `uploadUrl`, and the returned `publicUrl` SHALL become the banner value sent on Save. The seller SHALL be able to remove the banner, which sends an empty `banner_url`. A failed upload SHALL leave the previous banner in place and show an error line.

#### Scenario: Seller shop UI: an accepted banner is uploaded and previewed
- **WHEN** the seller picks a 2 MB `image/png` file
- **THEN** `getUploadUrlAction` is called once with `image/png`, the size and the name of the file, the file is PUT once to the returned `uploadUrl`, and the preview shows the returned `publicUrl`
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `uploads and previews`

#### Scenario: Seller shop UI: a wrong type or oversize banner is refused before upload
- **WHEN** the seller picks an `application/pdf` file, then an `image/png` of 10 MB + 1 byte, then an empty `image/png`
- **THEN** each shows an error line ("Chỉ chấp nhận ảnh JPEG, PNG hoặc WebP.", "Kích thước file không vượt quá 10MB." and "File ảnh không có dữ liệu." respectively) and `getUploadUrlAction` is called zero times
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `type and size refused`

#### Scenario: Seller shop UI: a file of exactly 10 MB is accepted
- **WHEN** the seller picks an `image/webp` file of exactly 10 MB
- **THEN** `getUploadUrlAction` is called once with the size 10485760
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `10 MB boundary accepted`

#### Scenario: Seller shop UI: a failed upload keeps the previous banner
- **WHEN** the presigned PUT answers HTTP 500 for a seller who already has banner B
- **THEN** the preview still shows B, an error line beginning "Upload thất bại" appears and Save still sends B
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `failed upload keeps previous banner`

#### Scenario: Seller shop UI: removing the banner clears it
- **WHEN** the seller clicks "Xóa banner" and saves
- **THEN** `UpsertStorefront` is called with an empty `bannerUrl` and the other fields unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `remove banner sends empty url`
