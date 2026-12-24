## MODIFIED Requirements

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
