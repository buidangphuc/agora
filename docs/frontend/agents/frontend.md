# Frontend guidelines v1

Components, props and token names: `docs/frontend/agents/catalog.json` (generated; `npm run catalog`). `components` lists the root package, `adapters` what the apps import.

Short on purpose. v1 changes come from `docs/frontend/experiments/p5-five-screens.md`; finding numbers in brackets.

## Hierarchy
- One primary action per view; secondary beside it; danger only for destructive actions.
- Never two primary buttons in one view. Navigation is a `Link`, never a button-styled link and never a bare `next/link` or `<a>`, which render like body text [1]. Button is for actions on the current page.

## Spacing and layout
- Use the spacing, radius and type scale from tokens only: no arbitrary values, no raw colours.
- Controls use the control radius, cards the card radius; do not mix within a screen.
- A page is `Page` from `packages/web/template/components/Page.tsx` (title, optional description, `width="wide"` or `"narrow"`); it renders the only `<h1>`. Group content in `Card`; do not hand-roll bordered boxes [2]. Forms are a single column.
- A form that carries personal data (name, address, phone, email) uses POST or a server action, never a GET form or the query string [3]. Validate on the server; native `required` alone is not validation [5].

## Look
- Airy and light: near-white page, white cards with a thin border and `shadow-card`, one indigo accent. Large radii: controls `rounded-xl`, cards and dialogs `rounded-2xl`. Body text is `text-base`; `text-sm` only for secondary text. Titles `text-3xl`, `md:text-4xl`.
- No promo badges, dense tables for browsing, or second accent colour. Product and list browsing uses a card grid (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-3`); tables are for tabular data.

## Cross-device (web and mobile web)
- Mobile-first: write the one-column layout first, add `sm:`, `md:`, `lg:` for wider screens. Breakpoints are fixed by tokens (640, 768, 1024).
- Every interactive control is at least 44 px tall (`min-h-touch`, already in the component class maps). Never shrink a control below it for density.
- A bottom action bar on mobile is the `BottomBar` adapter. It keeps the end of the page clear and publishes `--bottom-bar-height`; floating parts use `bottom-bar-offset`.
- Floating parts take their layer from the tokens: `z-content`, `z-sticky`, `z-bar`, `z-floating`, `z-notice`, `z-overlay`, `z-toast`.
- Work apps take their navigation from `WorkNav` (the server reads the `work_nav_folded` cookie with `isWorkNavFolded` of `adapters/workNavState`), pages their title from `PageHeader`, filters from `FilterBar` and icons from `Icon`.
- A state tag is `StatusTag` (one tone per meaning), a failed read `ErrorState`, a cursor list `Pagination` with `pathname`, `params` and `nextCursor`, and a table that must read on a phone `Table` with `stack` and `action` on its button column.
- Hover is never the only way to reach an action. No layout may scroll horizontally at 375 px.
- Tokens hold raw numbers and structured shadows so non-CSS platforms can consume `dist/tokens.json`; do not put CSS strings or units in `packages/web/tokens/src/tokens.mjs`. Native components are not part of this template yet (FE-0005).

- `fe-checks ui` refuses raw palette classes, raw `textarea` and `select`, the browser `confirm`, a hand-made `h1`, a second money formatter, a direct `next/link` (use `Link`, or `BoxLink` for a link the screen lays out itself) and a tone mark on the second vowel of an open oa, oe or uy syllable ("Huỷ", "Xoá", "khoá", "tuỳ"). An exception goes with its cause into `EXCEPTIONS` of `packages/web/checks/src/ui.mjs`.

## States
- Every interactive component shows default, hover, focus-visible, active, disabled, loading and error where they apply. Do not improvise a missing state; add it to the component.

## Empty and error states
- Say what happened and the next step, in plain words. No blame, no raw error codes; show the request id for support.

## Boundaries
- Feature code imports UI only from `packages/web/ui` and values only from `packages/web/tokens`. Use the existing component before writing a control; a missing variant is added to the component, not styled around it. The buyer, seller and admin apps import their Vietnamese facades from `@fe-platform/ui/adapters/<Name>`; a new app uses the root entry.
- Components never call the network. Data loads in server components or `lib/` functions through `lib/clients.ts` (`@fe-platform/contract` with `@fe-platform/gateway-server`); screens receive plain view models, never proto types. Failures are `ApiError`; `not_found` becomes `notFound()`.
- Every value on a screen (products, prices, carts, addresses, orders) comes from a gateway API through `lib/` loaders and server actions; money and totals are the backend's and are formatted, never computed. Nothing is hardcoded: a source scan test fails on static product lists, price literals and local cart state. When the backend cannot provide something, add a row to `docs/frontend/gaps.md` and show an honest empty or unavailable state; never invent a value.
- Screens that need a user use `guarded(next, fn)` (loaders) or `attempt(next, fn)` (actions) from `lib/guard.ts`; they send an expired session to `/session/refresh` and an anonymous visitor to `/login`. Action failures redirect with an error code (`?error=invalid`), never the backend message or personal data.
- Public routes must not import internal-only code.
- A component used by one feature stays in that feature until a second use appears.

## Layers
- `page.tsx` and server actions load and orchestrate. A file named `*View.tsx` renders from props only: no loader, session, gateway client, navigation or action import (it receives actions as props; a container beside it owns state, analytics and the action call). `domain/` holds pure functions (mappers, labels, parsing): no React, Next, ui, `lib/` or `server-only`. `lib/` holds loaders, guards and session. `npm run boundaries` checks both (FE-0007).
- Copy `app/(public)/shop/checkout` for a page split into `page.tsx` plus `CheckoutView.tsx`.

## Client flows
- One status union per flow (`idle`, `validating`, `submitting`, `error`), never several booleans (`isLoading`, `isSubmitting`, `hasError`).
- A multi-step client flow uses `useStepperEngine` from `@fe-platform/ui`: steps are a declared list with a `validate` each, not a `switch` in JSX. Editing an earlier step calls `invalidateFrom`.
- A single async action (a server action call, an upload) uses `useAsyncAction` from `@fe-platform/ui`; do not write `usePending` hooks or boolean flags named `pending`, `loading`, `saving` and the like (`npm run boundaries` flags them). `open` and other visibility toggles stay booleans. Wrap the app once in `AsyncActionProvider`: its `onError` runs when a task throws (never for a Next.js redirect or not-found), so the app can show one generic error.
- A result that arrives after the user moved on is dropped (pass the `AbortSignal` on); a submit cannot run twice. Steps that live in the URL and render on the server stay that way.

## Design before code
- A change that adds a screen or a flow writes its `design.md` from `docs/frontend/design-template.md`. Every invariant names the test that checks it.
- A screenshot or mock shows visible states and layout only. Do not turn focus moves, scroll resets, validation or unseen states nobody asked for into requirements, tasks or tests; list them as open questions.

## Tests
- Assert behaviour a user or caller can observe; no snapshot tests. Pure `domain/` code is tested without rendering; a view is tested from a fixture.

## Never
- Add a lint or type disable without a stated reason. Fixing beats silencing.
- Hand-edit generated code.

## Feedback loop
Run `npm run check` before reporting done. See `project.md`.
