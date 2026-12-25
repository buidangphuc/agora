## ADDED Requirements

### Requirement: A listing page describes one product to search engines

`/listing/<id>` SHALL render exactly one `application/ld+json` block of type `Product` with the listing title as
`name`, the text of the meta description as `description`, the absolute images (omitted when the listing has none), the
canonical URL as `url`, and one `Offer` with the price the page shows, `priceCurrency` `VND` and `availability`
`https://schema.org/InStock` or `https://schema.org/OutOfStock`. `aggregateRating` SHALL be present only when the
listing has at least one review. The block SHALL hold no `<` character.

#### Scenario: SEO-46 A listing page holds one Product block
- **WHEN** an anonymous crawler fetches `/listing/<id>` of a published listing with stock
- **THEN** the HTML holds one `application/ld+json` block of type `Product` whose `url` is the canonical URL and whose offer is in `VND` and `InStock`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/productJsonLd.test.tsx` `SEO-46 describes the listing as one product in stock`

#### Scenario: SEO-47 A sold-out listing is out of stock
- **WHEN** a crawler fetches the page of a listing with stock 0
- **THEN** the `availability` of the offer is `https://schema.org/OutOfStock`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/productJsonLd.test.tsx` `SEO-47 says out of stock when the shown variant is sold out`

#### Scenario: SEO-48 A listing without reviews has no rating
- **WHEN** a crawler fetches the page of a listing without reviews
- **THEN** the block has no `aggregateRating`, and a listing with 12 reviews has one with `reviewCount` 12
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/productJsonLd.test.tsx` `SEO-48 carries a rating only when there are reviews`

#### Scenario: SEO-49 A title cannot close the block
- **WHEN** a crawler fetches the page of a listing whose title contains `</script>`
- **THEN** the rendered block holds no `<` character and its `name` parses back to the title
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/productJsonLd.test.tsx` `SEO-49 a title with a closing script tag stays inside the block`

#### Scenario: SEO-50 The offer has the price the page shows
- **WHEN** a crawler fetches the page of a listing with a running flash sale
- **THEN** the `price` of the offer is the sale price
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/productJsonLd.test.tsx` `SEO-50 offers the price the page shows`
