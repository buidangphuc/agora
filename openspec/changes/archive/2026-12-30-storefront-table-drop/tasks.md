## 1. Listing

- [x] 1.1 Red, then code: migration `0004` drops `storefronts`, the down migration makes it again
- [x] 1.2 Red, then code: `SetFeatured` checks and locks the shop row without a write to `featured_set`
- [x] 1.3 The test of the release before follows the schema: its statements without the storefront

## 2. Common

- [x] 2.1 README, `FEATURES.yaml`
- [x] 2.2 Release to dev alone, count of listings before and after, e2e on dev
