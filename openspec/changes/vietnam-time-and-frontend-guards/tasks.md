## 1. Vietnam time

- [x] 1.1 Red tests: notification deadlines, order times on a UTC host, date-format scan in each app
- [x] 1.2 `formatVN` in `team-notification`, `src/domain/dateTime.ts` in the three apps

## 2. Login and page guards

- [x] 2.1 Red tests: seller register link, buyer `next`, framing policy, `safeNext`
- [x] 2.2 Seller link and wording, unused register code deleted, buyer `next`, `frame-ancestors 'none'`, `safeNext`

## 3. Thrown actions

- [x] 3.1 Red tests: hook log and `onError`, toast in the three apps, silent redirect
- [x] 3.2 `AsyncActionProvider`, wiring in each app's `ToastProvider`, vendored tarballs refreshed

## 4. Verification

- [x] 4.1 `openspec validate --strict`, `spec_sync.py --strict`, FEATURES.yaml entries, READMEs
