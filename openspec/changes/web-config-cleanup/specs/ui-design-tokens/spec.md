## MODIFIED Requirements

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
