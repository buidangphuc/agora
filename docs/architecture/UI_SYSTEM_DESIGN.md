# UI System Design & Frontend Architecture

> **Single Source of Truth** for frontend visual language, component taxonomy,
> design tokens, and technical architecture in the Agora polyrepo platform.
> Mirrors backend architectural standards in `ARCHITECTURE.md`.

---

## 1. Design Principles (Product-Specific Point of View)

Design principles act as grammar rules to resolve tradeoffs and maintain aesthetic integrity.

| Principle | Meaning & Concrete Interface Rule | Anti-pattern to Reject |
|---|---|---|
| **1. Clarity over Visual Clutter** | Visual hierarchy and whitespace dictate focus. Use 12px/14px/16px baseline type scale (20/24px for section headings, 30/36px display sizes only for hero and page titles). Reserve the brand color for primary calls to action, badges, and pricing. | Cramming 8px/9px micro-text everywhere, rainbow tags, or unspaced element borders. |
| **2. Unbreakable & Predictable Commerce** | Every transaction touchpoint (Add to Cart, Variant Selector, Checkout, RMA) must provide immediate feedback (loading spinner, optimistic feedback, or disabled state). | Silent clicks, ambiguous pricing breakdowns, or layout jumping during checkout. |
| **3. Token-First Guarantee** | No raw hex codes (`#123456`) or arbitrary values (`text-[9px]`, `p-[7px]`) in component code. Every style decision must resolve through the design token hierarchy. | Ad-hoc inline CSS utilities that drift across features. |
| **4. Zero Layout Shift (CLS = 0)** | Images, feeds, and banners must declare explicit aspect ratios (`aspect-square`, `aspect-2/1`). Dynamic data blocks must use skeleton fallbacks. | Content pushing down when images load or products pop into view. |

---

## 2. Three-Tier Design Tokens Architecture

Tokens are named design decisions stored as platform-neutral values, following the **W3C Design Tokens Community Group (DTCG)** model.

```
┌────────────────────────────────────────────────────────┐
│ Tier 1: Core Primitives                                │
│   color.primary-600  |  space.4                        │
│   radius.lg          |  fontFamily.sans                │
└───────────────────────────┬────────────────────────────┘
                            │ (referenced by)
┌───────────────────────────▼────────────────────────────┐
│ Tier 2: Semantic Aliases                               │
│   action-primary        = {color.primary-600}          │
│   surface-card          = {color.white}                │
│   border-subtle         = {color.neutral-200}          │
│   text-primary          = {color.neutral-900}          │
└───────────────────────────┬────────────────────────────┘
                            │ (bound to)
┌───────────────────────────▼────────────────────────────┐
│ Tier 3: Component Tokens                               │
│   Button primary background = {action-primary}         │
│   PriceTag sale colour      = {action-primary}         │
└────────────────────────────────────────────────────────┘
```

### A. Tier 1 - Core Tokens

Raw values live in [`packages/web/tokens`](../../packages/web/tokens/src/tokens.mjs) (`@fe-platform/tokens`): colours, spacing,
radii, type sizes, shadows, breakpoints and the touch target. The visual direction is decided in
[FE-0005](../frontend/adr/FE-0005-visual-direction-and-platforms.md). This page repeats no value.

`packages/web/config/src/tailwind.ts` builds the Tailwind theme from the package, and each app's `tailwind.config.ts`
re-exports it. It is the only other file with raw values: layout sizes (`max-w-page`, `h-chat`, ...), the type scale, radii and
the older `preline` shadows.

- **Type scale**: body and controls use the three smallest steps, section headings the next two; the two display sizes are for
  hero and page titles only. Nothing is smaller than 12px.
- **Radius**: controls `rounded-lg`, cards `rounded-xl`, dialogs and hero banners `rounded-2xl`.

### B. Tier 2 - Semantic Aliases

`semantic` in `packages/web/tokens/src/tokens.mjs` names the Tier 1 step behind each alias. The Tailwind config writes every
alias to `:root` as `--color-<name>` (light theme only) and exposes it as a colour, plus `danger`, `promo` and `success`.
Component code prefers aliases over primitives. Because Tailwind prefixes the utility, the names read `bg-action-primary`,
`text-text-primary`, `border-border-subtle`, `ring-focus-ring`.

Redefining a variable restyles every consumer. Opacity modifiers (`bg-action-primary/50`) work on aliases, which resolve through
`color-mix`.

### C. Tier 3 - Component Tokens
Class maps in `@fe-platform/tokens` and inside the components of `packages/web/ui` (the app facades are in `src/adapters/`)
and of an app's own `src/components/ui/*`, referencing Tier 2 only.

### D. Mapping to Ant Design's token model
Ant Design 5 derives Seed to Map to Alias to Component tokens through CSS-in-JS. We keep the same shape on
Tailwind without depending on `antd`:

| Ant Design | Agora |
|---|---|
| Seed token (`colorPrimary`, `borderRadius`, `fontSize`, `sizeUnit`) | Tier 1 in `packages/web/tokens` |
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
│    • Button, Input, Badge, Card, Modal, PriceTag, Stepper, Tabs, Skeleton   │
├──────────────────────────────────────────────────────────────────────────────┤
│ 2. COMPONENTS (Molecules)                                                    │
│    • SearchBar (Input + Button + Suggestions)                                │
│    • ProductCard (Card + Image + PriceTag + Badges)                          │
│    • QuantityPicker (Input + Increment/Decrement Buttons)                   │
│    • Rate (star rating, read-only or input)                                  │
├──────────────────────────────────────────────────────────────────────────────┤
│ 3. PATTERNS (Organisms & Domain Behaviors)                                   │
│    • FilterSidebar (Category, Price Range, Mall Facet)                       │
│    • OrderTimeline (Stepper Checkpoints + Saga Fallback)                     │
│    • CartGroups (Shop Header + Items)                                        │
│    • FlashSaleBlock (renders nothing without a real campaign source)         │
├──────────────────────────────────────────────────────────────────────────────┤
│ 4. TEMPLATES & LAYOUT SHELLS                                                 │
│    • Consumer Shell: Sticky Header, Mega Search, Bottom Nav, Toast Container │
│    • Merchant Shell: Collapsible Sidebar, Stat Metric Cards, Data Table Grid │
│    • Checkout Shell: Distraction-free Stepper Header, Secure Footer          │
└──────────────────────────────────────────────────────────────────────────────┘
```

---

## 4. Behaviour & State Matrix

Handoff and implementation defects arise from guessing missing states. Every interactive component must define 6 standard states:

| State | Visual Treatment | Implementation Requirement |
|---|---|---|
| **Default** | Resting elevation, border-gray-200, neutral background | Semantic token color mapping |
| **Hover** | `-translate-y-0.5`, subtle shadow enhancement, primary border tint | Smooth CSS transition (150-200ms) |
| **Active / Pressed** | Scale-down (`active:scale-95`), darker background | Instant tactile feedback |
| **Focus** | 2px solid ring (`focusRing`: `focus-visible:` only, never bare `focus:`), visible keyboard outline | Full Accessibility (A11y) navigation |
| **Disabled** | `opacity-50 pointer-events-none cursor-not-allowed` | `disabled` attribute + `aria-disabled` |
| **Loading** | Inline SVG spinner, preserved button width, disabled triggers | `isLoading` boolean prop |
| **Empty / Error** | Dedicated empty illustration + action link, error banner with recovery button | Contextual feedback |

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
  - `?q=query&category=cat_id&sort=price_asc&page=2`.
  - Enables browser back/forward history, shareable URLs, and server cache invalidation.
- **Transactional State ➔ Server Actions**:
  - Mutations (Add to cart, place order, update address) invoke Next.js Server Actions calling the Edge Gateway Connect-ES client.
  - Returns structured results: `{ ok: boolean, error?: string, data?: T }`.
  - Triggers Next.js `revalidatePath` to refresh server cache automatically.

### C. Performance & Image Handling
- Images must always be served via `getImageUrl()` helper with fallback placeholders.
- Strict `aspect-square` or predefined aspect ratio containers prevent Cumulative Layout Shift (CLS).
- Lazy loading enabled by default on below-the-fold feeds (`loading="lazy"`).

---

## 6. Ant Design Pattern Mapping

To avoid heavy `@ant-design` runtime dependencies while adopting its full enterprise phase coverage:

| Ant Design Pattern | Purpose | Agora Core Implementation |
|---|---|---|
| `Search / Card List` | High-density product discovery grid | `ListingGrid` + `ListingCard` (1:1 image, preline hover) |
| `Filter Table / Buckets` | Faceted search with count indicators | `FilterSidebar` + `SortBar` |
| `Step Form` | Multi-step transaction wizard | `Stepper` (Horizontal Checkout: Address → Ship → Pay → Confirm) |
| `Descriptions` | Structured Key-Value specs & metadata | `@fe-platform/ui/adapters/Descriptions` |
| `Result` | Post-action state (Order Success, Payment Fail) | `@fe-platform/ui/adapters/Result` |
| `Statistic` | Executive KPI cards with trends & prefixes | `@fe-platform/ui/adapters/Statistic` |
| `Timeline / Steps` | Sequential shipment & Saga checkpoints | `OrderTimeline.tsx` (Vertical Stepper) |
| `Workplace Dashboard` | Merchant center overview & fast actions | `apps/seller/src/app/seller/(dashboard)/page.tsx` + `SellerLayout` (`apps/seller/src/app/seller/layout.tsx`) |

---

## 7. Governance & Contribution Workflow

1. **New Component Rule**:
   - Before building a new ad-hoc UI element, check `@fe-platform/ui/adapters/*` and the app's `src/components/ui/`.
   - If a visual pattern is used in 3 or more places ("Three-uses rule"), it must be extracted into `src/components/ui/`, or into `packages/web/ui/src/adapters/` when a second app needs it, with typed variants and sizes.
2. **Token Modification Rule**:
   - Any new color, spacing, or radius must be declared in `packages/web/tokens` (a layout size in `packages/web/config/src/tailwind.ts`). No raw arbitrary brackets like `bg-[#abc]`.
3. **Verification Gate**:
   - `npm run check` (Biome linting + `tsc --noEmit` + Vitest) must pass on every PR touching `buyer`.
