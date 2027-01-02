## MODIFIED Requirements

### Requirement: A listing page unfurls as a product

`/listing/<id>` SHALL render `<title>` as `<listing title> | Agora`, a Vietnamese meta description (the listing
description collapsed to one line and cut to at most 160 characters, or `Mua <title> giá <price> trên Agora.`, with the price written by `formatMoney`, when the
description is empty), `link rel=canonical` as the absolute URL `<NEXT_PUBLIC_SITE_URL>/listing/<id>`, and
`og:title`, `og:description`, `og:url`, `og:site_name=Agora`, `og:type=product` and `og:image` (the listing's first
image, absolute). When the listing has no image, `og:image` SHALL be omitted. The page SHALL make one `getListing`
call per request for layout, page and metadata together: `loadListing` is the same request-cached call for all three, so the
page status and the metadata see the same visibility result. A listing that does not exist SHALL answer 404 with no `og:*`
tag and no canonical. When the listing read fails with an error other than not found, `generateMetadata` SHALL return the
root default metadata instead of throwing.

#### Scenario: SEO-4 A listing page has title, description, canonical and Open Graph tags

- **WHEN** an anonymous crawler fetches `/listing/<id>` of a published listing with an image
- **THEN** `<title>` is `<listing title> | Agora`, `og:type` is `product`, `og:site_name` is `Agora`, `og:url` equals the canonical `<NEXT_PUBLIC_SITE_URL>/listing/<id>`, and `og:image` is an absolute URL of the first image
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `SEO-4 the served title is the listing title with one Agora suffix`; `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `SEO-4 builds title, canonical and Open Graph product tags`; `packages/web/contract/src/views/listings.test.ts` `resolves the first image through the caller's resolver`; `apps/buyer/src/lib/gateway/listings.test.ts` `listListings maps request paging and view-maps results`

#### Scenario: SEO-5 A missing listing answers 404 without Open Graph tags

- **WHEN** a crawler fetches `/listing/does-not-exist`
- **THEN** the response status is 404 and the HTML contains no `og:*` meta tag and no `link rel=canonical`
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seo.feature` `SEO-5 A missing listing answers 404 without Open Graph tags`

#### Scenario: SEO-44 A held, banned or draft listing answers 404 without metadata

- **WHEN** an anonymous crawler fetches `/listing/<id>` of a listing whose status is held, banned or draft
- **THEN** the response status is 404, the HTML contains no `og:*` meta tag and no `link rel=canonical`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `SEO-5 a missing listing carries no Open Graph tag and no canonical`, `contexts/catalog/listing/internal/rpc/listing_visibility_test.go` `TestGetListingVisibility`

#### Scenario: SEO-6 A long description is cut at 160 characters

- **WHEN** a crawler fetches the page of a listing whose description is 400 characters with line breaks
- **THEN** `<meta name="description">` and `og:description` hold at most 160 characters and no line break
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `SEO-6 cuts a 400 character multi-line description at 160 with no line break`

#### Scenario: SEO-7 A listing without an image omits og:image

- **WHEN** a crawler fetches the page of a published listing that has no image
- **THEN** the HTML contains no `og:image` tag and the other `og:*` tags are present
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `SEO-7 omits og:image when the listing has no image and keeps the other tags`

#### Scenario: SEO-31 A listing read outage does not break the metadata build

- **WHEN** `getListing` rejects with an Unavailable error while `generateMetadata` runs for `/listing/<id>`
- **THEN** `generateMetadata` resolves to the root default title and description and does not throw
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `listing outage returns default metadata`

#### Scenario: SEO-8 A listing metadata build makes no extra gateway call

- **WHEN** the listing layout, page and `generateMetadata` run for one request
- **THEN** `getListing` is called exactly once
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/metadata.test.ts` `getListing is called once per request`
