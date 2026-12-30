## MODIFIED Requirements

### Requirement: A shop page unfurls with the shop identity

`/shop/<id>` SHALL render `<title>` as `<shop name> | Agora` where the name is the name of the shop from `shop` or, when
there is no shop, the shop label fallback; a Vietnamese description (the tagline, else `Cửa hàng <name> trên Agora`);
`link rel=canonical` `<NEXT_PUBLIC_SITE_URL>/shop/<shop id>`, with the requested value when no shop is found; and
`og:title`, `og:description`, `og:url`, `og:site_name=Agora`, `og:type=website` and `og:image` set to the banner of the
shop when one exists. The page SHALL look the shop up once per request for page and metadata together. When the look-up
gets no answer, or the value belongs to no shop, the page SHALL answer 200 with the fallback shop name, keep the canonical
and omit `og:image`; no 404 is added for an unknown value.

#### Scenario: SEO-9 A shop page uses the shop name and banner

- **WHEN** an anonymous crawler fetches `/shop/<shop id>` of a shop named "Cửa hàng Mai" and a banner
- **THEN** `<title>` is `Cửa hàng Mai | Agora`, `og:image` is the absolute banner URL, and the canonical is `<NEXT_PUBLIC_SITE_URL>/shop/<shop id>`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/metadata.test.ts` `SEO-9 uses the display name, tagline, banner and canonical`

#### Scenario: SEO-10 A shop whose storefront read fails still renders
- **WHEN** `shop` does not answer for `/shop/<id>`
- **THEN** `generateMetadata` resolves to the fallback shop name followed by ` | Agora` with no `og:image` and does not throw. The 200 status is asserted in e2e where practical.
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/metadata.test.ts` `SEO-10 a look-up without an answer`

#### Scenario: SEO-32 An unknown shop id renders with the fallback name

- **WHEN** a crawler fetches `/shop/unknown-seller` and no shop has that shop id, owner id or slug
- **THEN** `generateMetadata` resolves to the fallback shop label followed by ` | Agora` with no `og:image` and does not throw. The 200 status is asserted in e2e where practical.
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/metadata.test.ts` `SEO-32 an unknown value`

#### Scenario: SEO-11 A shop metadata build makes no extra gateway call

- **WHEN** `generateMetadata` and the shop page run for one request
- **THEN** `GetShop` is asked once for a shop id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/metadata.test.ts` `getStorefront is called once per request`
