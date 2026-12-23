# Contributing to shared packages

A change to a package under `packages/web/` must include:

1. The change itself, passing `npm run check` in `packages/web` and in the three apps: they import the source.
2. `npm run catalog` output committed when a component, prop or token changed.
3. For a rename or removal, every use updated in the same commit. Search the class name of a renamed token: a missing Tailwind class breaks neither the types nor the build; `packages/web/scripts/app-css.test.mjs` covers the classes of the shared packages only.
4. A missing variant or state is added to the component, never styled around in an app.

Review: the change owner is whoever owns `packages/web` (see `CODEOWNERS`); the reviewer confirms that no disable comment was added.
