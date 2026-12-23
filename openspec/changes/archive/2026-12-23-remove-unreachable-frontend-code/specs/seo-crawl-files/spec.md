## MODIFIED Requirements

### Requirement: No demo brand strings and a favicon

No `.ts` or `.tsx` source of a public page (non-test files under `team-frontend/src`) and no public UI string rendered by
`team-frontend` SHALL contain "Marketplace Showcase", "Polyrepo" or "BATDONGSAN SINH VIÊN". The site SHALL serve a favicon
declared by `<link rel="icon">` that answers 200 with an image content type.

#### Scenario: SEO-27 No public page shows a demo brand string

- **WHEN** a visitor opens `/` and `/search` and reads the page text and `<title>`
- **THEN** none contains "Marketplace Showcase", "Polyrepo" or "BATDONGSAN SINH VIÊN"
- **VERIFIED BY**: `team-frontend/src/app/brandStrings.test.ts` `SEO-28 no demo brand string in source`

#### Scenario: SEO-28 A source scan rejects a demo brand string

- **WHEN** `brandStrings.test.ts` scans every non-test `.ts` and `.tsx` file under `team-frontend/src` and one contains a demo brand string
- **THEN** the test fails, naming the file
- **VERIFIED BY**: `team-frontend/src/app/brandStrings.test.ts` `no demo brand string in source`

#### Scenario: SEO-29 The favicon is served

- **WHEN** a browser follows the `<link rel="icon">` href found on `/`
- **THEN** the response is 200 with a content type starting `image/`
- **VERIFIED BY**: `team-frontend/src/app/(shop)/(home)/page.test.tsx` `ships the icon file that Next links as the favicon`
