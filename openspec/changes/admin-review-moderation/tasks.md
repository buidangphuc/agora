## 1. E2e track

- [ ] 1.1 [e2e] capability: admin-moderation-ui scenario: "Review moderation: An admin hides a review of a reported listing"
- [ ] 1.2 The same scenario checks that the product page has no hide control for an admin session

## 2. Code track (admin)

- [x] 2.1 Red tests, then `listReviews` and `hideReview` in the gateway module
- [x] 2.2 Red tests, then `/admin/reviews` with the guards, the listing field, the star filter, the pages and the hide dialog
- [x] 2.3 Menu item and the link in a report row
- [x] 2.4 README and FEATURES.yaml

## 3. Code track (buyer), after the admin page

- [x] 3.1 Red test: a product page with an admin session has no hide control
- [x] 3.2 Delete the hide button, its action, its gateway call and the `isAdmin` prop
- [x] 3.3 README and FEATURES.yaml

## 4. Verification

- [x] 4.1 `npm run check` and `npm run build` green in `admin` and `buyer`
- [x] 4.2 `openspec validate admin-review-moderation --strict`, `spec_sync.py admin-review-moderation --strict` and `features-check`
- [ ] 4.3 e2e green on a stack
