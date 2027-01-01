## Why

PR 239 removed one lint line from `contracts/buf.yaml`. The CI took the whole folder for shared code, built all 17 contexts again (24 minutes), released them all and ran all scenarios. 17 of the 21 images were the same as before.

## What Changes

- Lint rules of the contract, tests and test data no longer count as code of an image.
- A context whose new build has the images that run, with the same settings, is not released.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv/{deploy,pipeline}.py`. A change of a `.proto` still builds every service; Go images come out the same where nothing changed for the service, so they are neither released nor tested.

## Non-goals

- Images of the web apps and of `ai` are not reproducible: a contract change releases them.
- The web images for `staging` are built with every build, also while it is off.

## Non-functional requirements

- Performance: a merge without a change of an image builds and releases nothing.

## Data classification

None: commits and image names.

## Threat model

- A file that does enter an image is taken for one that does not, and an old version keeps running: only names that the `.dockerignore` of the Go image leaves out and TypeScript tests are on the list; a test holds `buf.gen.yaml` and `.proto` as code.
