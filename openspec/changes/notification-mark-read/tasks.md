## 1. Code track (buyer)

- [x] 1.1 Red tests (unit, component): gateway module, server actions, row link, page
- [x] 1.2 `markNotificationRead` and `markAllNotificationsRead`, two server actions that revalidate `/notifications`
- [x] 1.3 `NotificationRowLink` and `MarkAllReadButton`; the page passes `totalUnread` through

## 2. E2E track (e2e)

- [x] 2.1 [e2e] capability: ui-account scenario: `A buyer clears unread notifications without touching another user`

## 3. Specs and docs

- [x] 3.1 `ui-account` delta, `apps/buyer/FEATURES.yaml`, `apps/buyer/README.md`
- [x] 3.2 `openspec validate --strict` and `spec_sync.py --strict`

## 4. Verification

- [ ] 4.1 `notification/mark_read.feature` green on a feature env
