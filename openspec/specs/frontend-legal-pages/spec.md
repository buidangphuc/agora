# frontend-legal-pages Specification

## Purpose
Publishes the legal pages of the marketplace, and asks users to accept the current Terms and Privacy Policy at sign-up and after a change.

## Requirements

### Requirement: Seven legal pages are public static pages in Vietnamese

`buyer` SHALL serve the pages `/dieu-khoan-su-dung`, `/chinh-sach-bao-mat`, `/quy-che-hoat-dong`, `/chinh-sach-doi-tra`, `/hang-cam-kinh-doanh`,
`/giai-quyet-khieu-nai` and `/dieu-khoan-nguoi-ban` to any caller including anonymous visitors, each rendered from `content/legal/<slug>.md` with a title
and a version header, and with the placeholder body "NỘI DUNG DO BỘ PHẬN PHÁP CHẾ CUNG CẤP" until the legal owner supplies text. The pages SHALL be
statically rendered, SHALL make no gateway call, and SHALL be listed in the sitemap and not disallowed in `robots.txt`.

#### Scenario: A legal page renders title, version and placeholder
- **WHEN** an anonymous visitor opens `/dieu-khoan-su-dung`
- **THEN** the response is 200 with an `h1` in Vietnamese, the text "Phiên bản" followed by the front-matter version, and the text "NỘI DUNG DO BỘ PHẬN PHÁP CHẾ CUNG CẤP"
- **VERIFIED BY**: `apps/buyer/src/features/legal/routes.test.tsx` `[A legal page renders title, version and placeholder] renders h1, Phiên bản and placeholder`

#### Scenario: All seven slugs resolve
- **WHEN** an anonymous visitor requests each of the seven slugs
- **THEN** each response is 200 and the sitemap contains exactly those 7 legal URLs
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/legal_pages.feature` `All seven slugs resolve`; `apps/buyer/src/features/legal/routes.test.tsx` `[All seven slugs resolve] sitemap contains exactly the 7 legal URLs`; `apps/buyer/src/features/legal/routes.test.tsx` `[All seven slugs resolve] generateStaticParams lists the seven slugs and dynamicParams is false`; `apps/buyer/src/features/legal/content.test.ts` `[All seven slugs resolve] exposes exactly the seven slugs`

#### Scenario: An unknown legal slug is not found
- **WHEN** a visitor opens `/chinh-sach-khong-ton-tai`
- **THEN** the response is 404 and the not-found page renders
- **VERIFIED BY**: `apps/buyer/src/features/legal/routes.test.tsx` `[An unknown legal slug is not found] page calls notFound`

#### Scenario: Legal pages need no login
- **WHEN** a visitor without a session cookie opens `/chinh-sach-bao-mat`
- **THEN** the response is 200 with no redirect to `/login`
- **VERIFIED BY**: `apps/buyer/src/features/legal/routes.test.tsx` `[Legal pages need no login] the legal route group makes no gateway or session call`

#### Scenario: Terms and privacy page versions equal the configured versions
- **WHEN** the unit suite reads `content/legal/dieu-khoan-su-dung.md` and `chinh-sach-bao-mat.md`
- **THEN** their `version` values equal `NEXT_PUBLIC_LEGAL_TERMS_VERSION` and `NEXT_PUBLIC_PRIVACY_POLICY_VERSION` and each is 1 to 32 characters, else the test fails
- **VERIFIED BY**: `apps/buyer/src/features/legal/content.test.ts` `[Terms and privacy page versions equal the configured versions] terms`, `[Terms and privacy page versions equal the configured versions] privacy`

### Requirement: The footer links the legal pages and carries the operator block

The consumer footer SHALL link all seven legal pages, SHALL link "Chính Sách Trả Hàng & Hoàn Tiền (RMA)" to `/chinh-sach-doi-tra` instead of
`/account/orders`, and SHALL show an operator block with four placeholder fields: company name, business registration number, address, and the Ministry
of Industry and Trade registration notice, each "[DO BỘ PHẬN PHÁP CHẾ CUNG CẤP]" until the legal owner fills them.

#### Scenario: Footer exposes the legal links
- **WHEN** any consumer page renders
- **THEN** the footer contains 7 links whose targets are the seven legal slugs and the RMA link target is `/chinh-sach-doi-tra`
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `[Footer exposes the legal links] RMA entry targets /chinh-sach-doi-tra, not /account/orders`

#### Scenario: Footer shows the operator placeholders
- **WHEN** any consumer page renders
- **THEN** the footer contains the four labelled operator fields and each shows "[DO BỘ PHẬN PHÁP CHẾ CUNG CẤP]"
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `the footer shows the four labelled operator fields with the placeholder`

#### Scenario: Footer never links legal pages that are missing
- **WHEN** the unit suite compares the footer link targets with the seven slugs
- **THEN** every footer legal link resolves to an existing page, no link points to `/account/orders` for the RMA entry, and an anonymous visitor sees the same footer without error
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `[Footer never links legal pages that are missing] every footer legal href has a content file`

### Requirement: Sign-up requires accepting the current Terms and Privacy Policy

`RegisterForm` SHALL show two unchecked checkboxes, one for the Terms and one for the Privacy Policy, each linking to its page in a new tab, and
`registerAction` SHALL call `AuthService.Register` with `terms_version` and `privacy_version` taken from `NEXT_PUBLIC_LEGAL_TERMS_VERSION` and
`NEXT_PUBLIC_PRIVACY_POLICY_VERSION` only when both checkboxes are accepted. The action SHALL make no `Register` call when either acceptance is absent.

#### Scenario: Registering with both boxes checked records two consents
- **WHEN** a visitor submits a valid username and password with both checkboxes checked
- **THEN** the account is created, the visitor is redirected as before, and `ListMyConsents` for that user returns 2 records (TERMS, PRIVACY_POLICY) at the current versions with source `register`
- **VERIFIED BY**: e2e/tests/e2e/features/frontend/legal_signup.feature::Registering with both boxes checked records two consents

#### Scenario: Unchecked box blocks submission
- **WHEN** a visitor submits the form with the Terms box unchecked
- **THEN** a Vietnamese field error is shown on that box, 0 requests reach the gateway and no account is created
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `[Unchecked box blocks submission] Terms unchecked blocks the submit and flags that box`

#### Scenario: A forged post without acceptance fields is refused
- **WHEN** a client posts the register server action without the `acceptTerms` or `acceptPrivacy` field
- **THEN** the action returns `ok:false` with a field error and the gateway receives 0 `Register` calls
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `[A forged post without acceptance fields is refused] missing %s makes no Register call`

#### Scenario: A stale version is reported to the user
- **WHEN** the build-time terms version differs from the identity current version and a visitor submits the form with both boxes checked
- **THEN** the identity response `INVALID_ARGUMENT` is shown as "Điều khoản đã được cập nhật. Vui lòng tải lại trang và đồng ý lại." and no account is created
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `[A stale version is reported to the user] INVALID_ARGUMENT on %s shows the reload message and creates no session`, `contexts/identity/identity/internal/rpc/register_consent_test.go` `TestRegisterWithStaleVersionIsRejectedAndNamesField`

#### Scenario: Boundary version length
- **WHEN** the unit suite builds the register request with the configured versions
- **THEN** each version string is sent unchanged and is at most 32 characters
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `[Boundary version length] each version string is sent unchanged and is at most 32 characters`

### Requirement: Users with stale acceptance are asked to accept again

For a signed-in user the shell SHALL call `PrivacyService.ListMyConsents` at most once per tab session and, when the latest TERMS or latest PRIVACY_POLICY
record is absent or has a version different from the current configured version, SHALL show a blocking dialog "Đồng ý" / "Đăng xuất" on every route
except the legal pages. "Đồng ý" SHALL call `PrivacyService.RecordConsent` with TERMS and PRIVACY_POLICY at the current versions, `granted=true`,
source `account`. An anonymous visitor SHALL never see the dialog and SHALL cause 0 `PrivacyService` calls.

#### Scenario: A legacy user is prompted and accepts
- **WHEN** a signed-in user with no TERMS or PRIVACY_POLICY row loads `/`, then clicks "Đồng ý"
- **THEN** the dialog appeared before the click, `RecordConsent` was called once with 2 records, the dialog closes within 1 second, and a reload shows no dialog
- **VERIFIED BY**: `apps/buyer/src/features/legal/actions.test.ts` `[A legacy user is prompted and accepts] no TERMS or PRIVACY_POLICY row needs acceptance`; `apps/buyer/src/features/legal/LegalReacceptance.test.tsx` `[A legacy user is prompted and accepts] shows the blocking dialog, Đồng ý records once and closes it`; `apps/buyer/src/features/legal/actions.test.ts` `[A legacy user is prompted and accepts] records TERMS and PRIVACY_POLICY at the current versions once`; `apps/buyer/src/features/legal/actions.test.ts` `[Up-to-date users are not prompted] latest TERMS and PRIVACY_POLICY equal the current versions`; `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `[A legacy user is prompted and accepts] the shell imports and mounts LegalReacceptance`; `contexts/identity/identity/internal/rpc/privacy_test.go` `TestPrivacyRecordConsentAcceptsCurrentLegalAndListedSellerTerms`

#### Scenario: A newer Terms version triggers the prompt
- **WHEN** a signed-in user whose latest TERMS version is older than the current version loads any non-legal page
- **THEN** the dialog shows with 2 actions and the legal pages stay readable without it
- **VERIFIED BY**: `apps/buyer/src/features/legal/LegalReacceptance.test.tsx` `[A newer Terms version triggers the prompt] legal pages stay readable: no dialog on a legal route`

#### Scenario: Up-to-date users are not prompted
- **WHEN** a signed-in user whose latest TERMS and PRIVACY_POLICY versions equal the current ones loads 3 pages in one tab
- **THEN** no dialog shows and `ListMyConsents` is called at most once
- **VERIFIED BY**: `apps/buyer/src/features/legal/LegalReacceptance.test.tsx` `[Up-to-date users are not prompted] a remembered check skips the lookup entirely`

#### Scenario: Anonymous visitors are never prompted
- **WHEN** an anonymous visitor loads `/`
- **THEN** no dialog shows and the gateway receives 0 `PrivacyService` calls
- **VERIFIED BY**: `apps/buyer/src/features/legal/actions.test.ts` `[Anonymous visitors are never prompted] no session returns signedIn:false with 0 gateway calls`

#### Scenario: Consent lookup failure does not block browsing
- **WHEN** `ListMyConsents` fails with `UNAVAILABLE` for a signed-in user
- **THEN** no dialog shows, the page renders normally and no error is surfaced to the user
- **VERIFIED BY**: `apps/buyer/src/features/legal/LegalReacceptance.test.tsx` `[Consent lookup failure does not block browsing] a rejected action shows no dialog and no error`

#### Scenario: Declining signs the user out
- **WHEN** a prompted user clicks "Đăng xuất"
- **THEN** the session cookies are cleared, the user lands on `/` as anonymous and no consent row is written
- **VERIFIED BY**: `apps/buyer/src/features/legal/LegalReacceptance.test.tsx` `[Declining signs the user out] Đăng xuất calls logout and records nothing`

### Requirement: The consent banner is Vietnamese and records signed-in choices

The banner SHALL use Vietnamese labels ("Tùy chọn cookie", "Phân tích", "Tiếp thị", "Cá nhân hóa", "Từ chối tất cả", "Lưu lựa chọn", "Chấp nhận tất cả",
"Cài đặt cookie") and SHALL keep the cookie behaviour of the `consent` capability unchanged. When a signed-in user commits a choice the frontend SHALL
also call `PrivacyService.RecordConsent` once with one record per purpose whose value changed (all three when no prior cookie exists), version `"1"`,
source `banner`. For an anonymous visitor it SHALL make no `PrivacyService` call.

#### Scenario: Banner text is Vietnamese
- **WHEN** the banner opens for a visitor with no cookie
- **THEN** the dialog title is "Tùy chọn cookie", the three groups are labelled "Phân tích", "Tiếp thị", "Cá nhân hóa", and no English label from the previous banner remains
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `title is Tùy chọn cookie, groups are Phân tích / Tiếp thị / Cá nhân hóa, no English label remains`

#### Scenario: Signed-in save records only changed purposes
- **WHEN** a signed-in user whose cookie is `a=1&m=0&p=0` turns on "Cá nhân hóa" and clicks "Lưu lựa chọn"
- **THEN** the cookie becomes `a=1&m=0&p=1`, `RecordConsent` is called once with exactly 1 record (PERSONALIZATION, granted, source `banner`) and `ListMyConsents` shows it as the newest row
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `[Signed-in save records only changed purposes] passes the cookie read before the write and the new groups`; `apps/buyer/src/features/consent/actions.test.ts` `[Signed-in save records only changed purposes] one record for the single changed purpose`; `apps/buyer/src/lib/gateway/privacy.test.ts` `[Signed-in save records only changed purposes] sends exactly the given records in one call, mapped to proto purposes`; `contexts/identity/identity/internal/rpc/privacy_test.go` `TestPrivacyRecordConsentBannerStoresOneRowPerPurpose`

#### Scenario: First choice records all three purposes
- **WHEN** a signed-in user with no consent cookie clicks "Từ chối tất cả"
- **THEN** `RecordConsent` is called once with 3 records, all `granted=false`
- **VERIFIED BY**: `apps/buyer/src/features/consent/actions.test.ts` `[First choice records all three purposes] no prior cookie records three denied rows in one call`

#### Scenario: Anonymous choice is cookie only
- **WHEN** an anonymous visitor clicks "Chấp nhận tất cả"
- **THEN** the cookie is `v=1&a=1&m=1&p=1&ts=<unix>` and the gateway receives 0 `PrivacyService` calls
- **VERIFIED BY**: `apps/buyer/src/features/consent/actions.test.ts` `[Anonymous choice is cookie only] no session means 0 gateway calls`

#### Scenario: Ledger write failure keeps the cookie choice
- **WHEN** a signed-in user commits a choice and `RecordConsent` fails with `UNAVAILABLE`
- **THEN** the cookie still holds the new choice, the banner closes and no error dialog is shown
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `[Ledger write failure keeps the cookie choice] a rejected ledger action leaves the cookie, closes the banner, shows no error`, `apps/buyer/src/features/consent/ConsentBanner.test.tsx` `Reject all writes v=1&a=0&m=0&p=0 and removes the banner`

### Requirement: Seller onboarding links the seller terms and records acceptance

`seller` SHALL link the seller terms text to `/dieu-khoan-nguoi-ban` on the buyer app, and after `BecomeSeller` succeeds SHALL call
`PrivacyService.RecordConsent` with one SELLER_TERMS record (`granted=true`, version `SELLER_TERMS_VERSION`, source `seller_onboarding`).

#### Scenario: Terms link opens the seller terms page
- **WHEN** a user on `/seller/new` follows the terms link
- **THEN** the link target is the buyer app URL ending in `/dieu-khoan-nguoi-ban`, it opens in a new tab and the page returns 200
- **VERIFIED BY**: `apps/buyer/src/features/legal/content.test.ts` `[All seven slugs resolve] %s has a content file and a readable page`

#### Scenario: Accepting seller terms records a ledger row
- **WHEN** a buyer clicks "Đồng ý và trở thành Người Bán" and `BecomeSeller` succeeds
- **THEN** `ListMyConsents` returns a SELLER_TERMS row with the seller terms version and source `seller_onboarding`
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_onboarding_ui.feature` `Seller onboarding UI: a buyer becomes a seller in the browser`; `apps/seller/src/features/seller/onboarding.test.ts` `[Accepting seller terms records a ledger row] RecordConsent carries one SELLER_TERMS record after BecomeSeller`; `apps/seller/src/features/seller/onboarding.test.ts` `[Accepting seller terms records a ledger row] the displayed version is the recorded version`; `contexts/identity/identity/internal/rpc/privacy_test.go` `TestPrivacyRecordConsentAcceptsCurrentLegalAndListedSellerTerms`

#### Scenario: Denied BecomeSeller writes no consent row
- **WHEN** `BecomeSeller` fails with `PERMISSION_DENIED`
- **THEN** the denied screen shows and `RecordConsent` is called 0 times
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `[Denied BecomeSeller writes no consent row] permission denied never calls RecordConsent`

#### Scenario: Consent write failure does not undo seller status
- **WHEN** `BecomeSeller` succeeds and `RecordConsent` fails with `UNAVAILABLE`
- **THEN** the user is redirected as a seller and no error is shown to the user
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `[Consent write failure does not undo seller status] RecordConsent UNAVAILABLE still sets the session cookie and redirects without error`

### Requirement: The seller terms version is one value in the app, in identity and on the page

The seller app SHALL hold the seller terms version as a constant and SHALL read no setting for it. The constant SHALL equal the first entry of
`SELLER_TERMS_VERSIONS` of `identity` in compose and in GitOps, and the `version` of `content/legal/dieu-khoan-nguoi-ban.md`.

#### Scenario: The four places hold the same seller terms version
- **WHEN** the unit suite reads the constant, the compose file, the GitOps values of `identity` and the legal page
- **THEN** all four hold the same version, else the test fails
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/onboardingTerms.test.ts` `the constant equals the version of compose, GitOps and the legal page`
