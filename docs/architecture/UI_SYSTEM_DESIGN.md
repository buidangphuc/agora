# UI System Design & Frontend Architecture

> **Single Source of Truth** for frontend visual language, component taxonomy,
> design tokens, and technical architecture of the four web apps (`apps/buyer`, `apps/seller`, `apps/admin`, `apps/shipping`)
> and the shared packages (`packages/web`).
> Mirrors backend architectural standards in `ARCHITECTURE.md` and `DATA_ARCHITECTURE.md`.

---

## 1. Design Principles (Product-Specific Point of View)

Design principles act as grammar rules to resolve tradeoffs and maintain aesthetic integrity.

| Principle | Meaning & Concrete Interface Rule | Anti-pattern to Reject |
|---|---|---|
| **1. Clarity over Visual Clutter** | Visual hierarchy and whitespace dictate focus. Use 12px/14px/16px baseline type scale (20/24px for section headings, 30/36px display sizes only for hero and page titles). Reserve the brand color (`primary-600`) for primary calls to action, badges, and pricing. | Cramming 8px/9px micro-text everywhere, rainbow tags, or unspaced element borders. |
| **2. Unbreakable & Predictable Commerce** | Every transaction touchpoint (Add to Cart, Variant Selector, Checkout, RMA) must provide immediate feedback (loading spinner, optimistic feedback, or disabled state). | Silent clicks, ambiguous pricing breakdowns, or layout jumping during checkout. |
| **3. Token-First Guarantee** | No raw hex codes (`#123456`) or arbitrary values (`text-[9px]`, `p-[7px]`) in component code. Every style decision must resolve through the design token hierarchy. | Ad-hoc inline CSS utilities that drift across features. |
| **4. Zero Layout Shift (CLS = 0)** | Images, feeds, and banners must declare explicit aspect ratios (`aspect-square`, `aspect-2/1`). Dynamic data blocks must use skeleton fallbacks. | Content pushing down when images load or products pop into view. |

---

## 2. Three-Tier Design Tokens Architecture

Tokens are named design decisions stored as platform-neutral values, following the **W3C Design Tokens Community Group (DTCG)** model.

```
┌────────────────────────────────────────────────────────┐
│ Tier 1: Core Primitives                                │
│   color.primary-600           |  space.4               │
│   radius.xl                   |  fontFamily.sans       │
└───────────────────────────┬────────────────────────────┘
                            │ (referenced by)
┌───────────────────────────▼────────────────────────────┐
│ Tier 2: Semantic Aliases                               │
│   action-primary        = primary-600                  │
│   surface-card          = white                        │
│   border-subtle         = neutral-200                  │
│   text-primary          = neutral-900                  │
└───────────────────────────┬────────────────────────────┘
                            │ (bound to)
┌───────────────────────────▼────────────────────────────┐
│ Tier 3: Component Tokens                               │
│   button.variant.primary = bg-action-primary ...       │
│   card.base              = rounded-2xl ...             │
│   input.base             = rounded-xl ...              │
└────────────────────────────────────────────────────────┘
```

### A. Tier 1 - Core Tokens (`packages/web/tokens/src/tokens.mjs`)

The colours, the shadows of the platform and the touch target are data in [`@fe-platform/tokens`](../../packages/web/tokens/src/tokens.mjs).
[FE-0005](../frontend/adr/FE-0005-visual-direction-and-platforms.md) decides the visual direction. `packages/web/config/src/tailwind.ts`
turns them into the Tailwind theme and adds the type scale, radii, layout sizes (`max-w-page`, `h-chat`, ...) and the older
`preline` shadows that the apps use. Each app's `tailwind.config.ts` re-exports that file. Raw values live in these two files only,
and this page does not repeat them.

- **Colours**: `primary` (brand, 50-950), `neutral` (50-900) and `accent.*` (danger, promo, success).
- **Type scale**: `text-xs` to `text-base` for body and controls, `text-lg` to `text-2xl` for section headings, `text-3xl` and up
  for hero and page titles only. Nothing is smaller than 12px.
- **Spacing**: the Tailwind default on the 4px baseline, plus the step `18`.
- **Elevation**: `shadow-card` for a resting card, `shadow-pop` for a hovered card, a dialog and a toast.
- **Radius**: button, input and select `rounded-xl`; card, dialog and toast `rounded-2xl`; small parts such as a checkbox `rounded-lg`.
- **Touch target**: `min-h-touch` on every interactive control.

### B. Tier 2 - Semantic Aliases (`semantic` in `packages/web/tokens/src/tokens.mjs`)

`semantic` names the Tier 1 step behind each alias. The plugin in `packages/web/config/src/tailwind.ts` writes every alias to
`:root` as `--color-<name>` and exposes it as a Tailwind colour, plus `danger`, `promo` and `success`; the global style sheet of an app (`@fe-platform/config/shop.css` for buyer and seller)
only uses them. Component code prefers aliases over primitives. Because Tailwind prefixes the utility, the names read
`bg-action-primary`, `text-text-primary`, `border-border-subtle`, `ring-focus-ring`.

The tokens package also defines a dark theme; the apps emit only the light one. Alias colours accept Tailwind opacity
modifiers (`bg-surface-card/80`), because `colorVar` in `packages/web/tokens/src/resolve.mjs` builds them with `color-mix`.

### C. Tier 3 - Component Tokens
Class maps in `@fe-platform/tokens` (`components` in `tokens.mjs`) and inside the components of `packages/web/ui` (the app facades are in `src/adapters/`)
and of an app's own `src/components/ui/*`, referencing Tier 2 only.

### D. Mapping to Ant Design's token model
Ant Design 5 derives Seed to Map to Alias to Component tokens through CSS-in-JS. We keep the same shape on
Tailwind without depending on `antd`:

| Ant Design | Agora |
|---|---|
| Seed token (`colorPrimary`, `borderRadius`, `fontSize`, `sizeUnit`) | Tier 1 in `packages/web/tokens/src/tokens.mjs` and `packages/web/config/src/tailwind.ts` |
| Map token (`colorPrimaryBg`, `colorPrimaryHover`, ...) | Tier 1 scales 50-950 (pre-derived, not computed) |
| Alias token (`colorText`, `colorBgContainer`, `colorBorderSecondary`, ...) | Tier 2 CSS variables |
| Component token (`Button.primaryColor`, ...) | Tier 3 class maps in `packages/web/ui` and an app's own `src/components/ui/*` |
| Layout `Grid` (24 columns) / `Space` | Tailwind grid + `gap-*` on the 4px scale |
| Exception 403/404/500 | `src/app/not-found.tsx`, `src/app/error.tsx` |
| Skeleton | Per-route `loading.tsx`, e.g. `apps/buyer/src/app/(shop)/cart/loading.tsx` |

Enforcement: `npm run check` runs `fe-checks tokens` (from `@fe-platform/checks`), which rejects raw hex, `rgb()`/`hsl()`, arbitrary
`utility-[...]` values and inline style colours in `src/**/*.tsx`; `// tokens-allow: <reason>` exempts one line.

---

## 3. Component Taxonomy

Following the **Primitives → Components → Patterns → Templates** hierarchy (avoiding vocabulary disputes between atoms and molecules):

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ 1. PRIMITIVES (Atoms)                                                        │
│    • Button, Input, Badge, Card, Modal, PriceTag, Stepper, Tabs, Skeleton    │
├──────────────────────────────────────────────────────────────────────────────┤
│ 2. COMPONENTS (Molecules)                                                    │
│    • SearchBar (Input + Button + Suggestions)                                │
│    • ListingCard (Card + Image + PriceTag + Badges)                          │
│    • QuantityPicker (Input + Increment/Decrement Buttons)                    │
│    • Rate, RateInput (stars, read and write)                                 │
├──────────────────────────────────────────────────────────────────────────────┤
│ 3. PATTERNS (Organisms & Domain Behaviors)                                   │
│    • FilterSidebar (Category, Price Range, Rating, Tag and SKU Facets)       │
│    • OrderTimeline (Moves of the parcel + Saga Steps)                        │
│    • CartGroups (Shop Header + Items)                                        │
│    • FlashSaleBlock (a stub today: always renders nothing)                   │
├──────────────────────────────────────────────────────────────────────────────┤
│ 4. TEMPLATES & LAYOUT SHELLS                                                 │
│    • Consumer Shell: Sticky Header, Search Bar, Footer, Floating Chat        │
│    • Merchant Shell: Sidebar, Navigation Drawer on small screens             │
│    • Checkout Shell: Distraction-free Stepper Header, Secure Footer          │
└──────────────────────────────────────────────────────────────────────────────┘
```

---

## 4. Behaviour & State Matrix

Handoff and implementation defects arise from guessing missing states. Every interactive component must define these states.
The class maps are in `packages/web/tokens/src/tokens.mjs`:

| State | Visual Treatment | Implementation Requirement |
|---|---|---|
| **Default** | `border-border-strong` or `border-border-subtle`, `bg-surface-card`; cards rest on `shadow-card` | Semantic token color mapping |
| **Hover** | Button: `hover:bg-action-primary-hover` or `hover:bg-surface-muted`. Card (`hoverable`): `hover:border-border-strong hover:shadow-pop` | Cards use a CSS transition of 200ms |
| **Active / Pressed** | No own style in the shared components | None |
| **Focus** | 2px ring for keyboard focus (`focus-visible:ring-2 focus-visible:ring-focus-ring`; `focusRing` in `adapters/focus.ts`) | Never a bare `focus:` |
| **Disabled** | `text-text-disabled` | `disabled` attribute; the `Button` adapter also sets `aria-disabled` |
| **Loading** | Spinner over the button, the label stays in place with `opacity-0`, so the width does not change | `isLoading` on the `Button` adapter, `loading` in `@fe-platform/ui`; sets `disabled` and `aria-busy` |
| **Empty / Error** | `Empty` with an action, `ErrorState` (`adapters/DataState`) or `Alert` with a retry button | Contextual feedback |

---

## 5. Technical Frontend Architecture (Next.js 15 App Router)

### A. Server Components vs Client Boundaries
1. **Server Components (RSC) by Default**:
   - All page layouts, SEO metadata, Initial Product Feeds, Category Trees, and Server-Side Filter reads run as Server Components.
   - Zero client JS payload for static displays; fast Time to First Byte (TTFB).
2. **Client Components as Leaf Islands**:
   - Isolated only at interactivity boundaries: `CartQuantityControl`, `PurchasePanel`, `SearchBar`, `VariantSelector`.
   - Never mark an entire page as `"use client"` unless strictly necessary.

### B. State Management Strategy
- **Global & Search State ➔ URL SearchParams**:
  - `?q=query&category=cat_id&sort=price_asc&page=2`, plus `seller`, `minPrice`, `maxPrice`, `minRating` and one `tag.<group>` or
    `sku.<group>` per facet group (`apps/buyer/src/features/search/domain/url.ts`).
  - Enables browser back/forward history, shareable URLs, and server cache invalidation.
- **Transactional State ➔ Server Actions**:
  - Mutations (Add to cart, place order, update address) invoke Next.js Server Actions calling the Edge Gateway Connect-ES client.
  - Returns `ActionResult`: `{ ok: true, data? }` or `{ ok: false, error }` (`@fe-platform/contract/action-result`).
  - Triggers Next.js `revalidatePath` to refresh server cache automatically.

### C. Performance & Image Handling
- Image keys are resolved with the `getImageUrl()` helper and shown with the `Image` component, which has a fallback placeholder.
- Strict `aspect-square` or predefined aspect ratio containers prevent Cumulative Layout Shift (CLS).
- Lazy loading enabled by default on below-the-fold feeds (`loading="lazy"`).

---

## 6. Ant Design Pattern Mapping

To avoid heavy `@ant-design` runtime dependencies while adopting its full enterprise phase coverage:

| Ant Design Pattern | Purpose | Agora Core Implementation |
|---|---|---|
| `Search / Card List` | High-density product discovery grid | `ListingGrid` + `ListingCard` (1:1 image, hoverable card) |
| `Filter Table / Buckets` | Faceted search with count indicators | `FilterSidebar` + `SortBar` |
| `Step Form` | Multi-step transaction wizard | `Stepper` (Horizontal Checkout: Address → Ship → Pay → Confirm) |
| `Descriptions` | Structured Key-Value specs & metadata | `@fe-platform/ui/adapters/Descriptions` |
| `Result` | Post-action state (Order Success, Payment Fail) | `@fe-platform/ui/adapters/Result` |
| `Statistic` | Executive KPI cards with trends & prefixes | `@fe-platform/ui/adapters/Statistic` |
| `Timeline / Steps` | Sequential moves of the parcel & Saga checkpoints | `OrderTimeline.tsx` on `@fe-platform/ui/adapters/Timeline` |
| `Workplace Dashboard` | Merchant center overview & fast actions | `apps/seller/src/app/seller/(dashboard)/page.tsx` + `SellerLayout` (`apps/seller/src/app/seller/layout.tsx`) |

---

## 7. Governance & Contribution Workflow

1. **New Component Rule**:
   - Before building a new ad-hoc UI element, check `@fe-platform/ui/adapters/*` and the app's `src/components/ui/`.
   - If a visual pattern is used in 3 or more places ("Three-uses rule"), it must be extracted into `src/components/ui/`, or into `packages/web/ui/src/adapters/` when a second app needs it, with typed variants and sizes.
2. **Token Modification Rule**:
   - Any new color or shadow must be declared in `packages/web/tokens/src/tokens.mjs`, any new spacing, radius or layout size in
     `packages/web/config/src/tailwind.ts`. No raw arbitrary brackets like `bg-[#abc]`.
3. **Verification Gate**:
   - `npm run check` (Biome, `tsc --noEmit`, `fe-checks tokens`, `fe-checks boundaries`, Vitest) must pass in every app that a PR
     touches. A change to a shared package must pass in all four apps and in `packages/web`.
