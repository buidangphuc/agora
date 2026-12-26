# ui-design-tokens Specification

## Purpose
Defines the design-token contract of `buyer`: three tiers (primitive, semantic alias, component),
modelled on Ant Design's Seed/Map/Alias token derivation and on `docs/architecture/UI_SYSTEM_DESIGN.md` §2,
and the lint that keeps component code on tokens.

## Requirements

### Requirement: Tier 1 primitive tokens are declared once in the Tailwind config

The brand and neutral colour values SHALL be declared in `packages/web/tokens` (`@fe-platform/tokens`), and this specification
SHALL NOT repeat them. `@fe-platform/config/tailwind`, which the `tailwind.config.ts` of each app re-exports, SHALL build from that
package the brand `primary` scale 50–950, whose `DEFAULT` is the step behind `action-primary`, the neutral scale 50–900 and the
accents `danger`, `promo` and `success`. That config SHALL be the only other place that declares raw values: the light promo tint,
the layout sizes, the radii, the shadows `preline-card` and `preline-hover`, and a type scale limited to 12, 14, 16, 20 and 24 px
for UI text plus 30 and 36 px display sizes reserved for hero and page-title headings.

#### Scenario: The brand scale resolves from the config

- **WHEN** a component uses `bg-primary-500`
- **THEN** the computed background colour is the `primary-500` value of `@fe-platform/tokens`
- **VERIFIED BY**: `apps/buyer/src/app/tokens.test.ts` `Tier 1: bg-primary-500 resolves to the platform primary scale`

#### Scenario: Text below 12px is not available

- **WHEN** the built CSS is searched for a font-size below 12px generated from the type scale
- **THEN** none is found
- **VERIFIED BY**: `apps/buyer/src/app/tokens.test.ts` `type scale: no generated font-size is below 12px or off the 12/14/16/20/24/30/36 scale`

### Requirement: Tier 2 semantic aliases are CSS variables mapped into Tailwind

The Tailwind plugin of `@fe-platform/config` SHALL write the semantic aliases into `:root` as CSS custom properties
that reference Tier 1 values, and SHALL expose them as colours. The buyer and the seller app SHALL load one global style
sheet, `@fe-platform/config/shop.css`. The aliases are: `action-primary`, `action-primary-hover`,
`surface-page`, `surface-card`, `surface-muted`, `border-subtle`, `border-strong`, `text-primary`,
`text-secondary`, `text-disabled`, `text-inverse`, `danger`, `promo`, `success`, `focus-ring`. Component
code SHALL prefer aliases over primitives for colour.

#### Scenario: Changing an alias restyles every user of it

- **WHEN** `--color-action-primary` is overridden on `:root` in a test page
- **THEN** a primary `Button` and a sale `PriceTag` both render with the overridden colour, with no
  component code changed
- **VERIFIED BY**: `apps/buyer/src/app/tokens.test.ts` `Tier 2: bg-action-primary reads --color-action-primary, which is the brand colour`

### Requirement: A token lint rejects raw values in component code

`fe-checks tokens` SHALL scan `src/**/*.tsx` (excluding `src/generated/**`) and exit non-zero when
it finds a raw hex colour, an `rgb(`/`hsl(` literal, an arbitrary Tailwind value (`<utility>-[...]`) or an
inline `style` colour, printing `file:line` and the offending token for each. `npm run check` SHALL run it.
An explicit allow-list comment `// tokens-allow: <reason>` on the same line SHALL exempt a single line.

#### Scenario: A new arbitrary value fails the gate

- **WHEN** a developer adds `className="text-[9px]"` to any component and runs `npm run check`
- **THEN** the check fails and names that file, line and `text-[9px]`
- **VERIFIED BY**: `packages/web/checks/src/tokens.test.mjs` `exits non-zero and names file, line and token for a new arbitrary value`

#### Scenario: The current tree is clean

- **WHEN** `npm run check` runs on the branch after this change
- **THEN** the token lint reports 0 violations
- **VERIFIED BY**: `apps/buyer/src/lib/check-tokens.test.ts` `finds no violation in the current source tree`

### Requirement: The app has Exception and loading shells

Following the Ant Design Exception (404/500) and Skeleton patterns, `src/app/not-found.tsx` SHALL render a
404 result with a link home, `src/app/error.tsx` SHALL render a recoverable error result with a retry
action, and `src/app/loading.tsx` SHALL render a skeleton that reserves the layout of the page shell.

#### Scenario: Unknown route shows the 404 result

- **WHEN** a user opens `/does-not-exist`
- **THEN** the page shows a "not found" result with a visible link back to `/`, and the HTTP status is 404
- **VERIFIED BY**: `apps/buyer/src/app/shells.test.tsx` `not-found shows a 404 result with a link home`

#### Scenario: A thrown page error is recoverable

- **WHEN** a server component throws during render
- **THEN** the error result is shown with a "Thử lại" (retry) button that re-renders the segment
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/listings.test.ts` `getListing rethrows non-NotFound errors`; `apps/buyer/src/app/(shop)/listing/[id]/layout.test.tsx` `a failed listing read rejects with its own error, not a 404`; `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `rejects with the error of a failed listing read`; `apps/buyer/src/app/(shop)/listing/[id]/states.test.tsx` `renders an error Alert whose Thử lại action calls reset()`; `apps/buyer/src/app/errorRetry.test.tsx` `route error boundaries: retry re-fetches server data`

### Requirement: Server Actions share one result type

`src/lib/action-result.ts` SHALL export `ActionResult<T> = { ok: true; data?: T } | { ok: false; error: string }`
plus helpers `ok(data?)` and `fail(error)`, as the single result shape required by `UI_SYSTEM_DESIGN.md` §5.
Each phase change SHALL migrate only the actions it owns: cart and order actions belong to
`ui-phase-cart-checkout`, address/auth/account actions to `ui-phase-account`, listing/review/Q&A actions to
`ui-phase-product-detail`, seller actions to `ui-phase-seller`, order-detail actions to `ui-phase-orders`.

#### Scenario: A failed action is typed as an error

- **WHEN** a Server Action returns `fail("Hết hàng")`
- **THEN** TypeScript narrows on `ok === false` to a value whose `error` is `"Hết hàng"`, and `data` is not
  accessible on that branch
- **VERIFIED BY**: `packages/web/contract/src/action-result.test.ts` `fail() narrows to an error and exposes no data`
