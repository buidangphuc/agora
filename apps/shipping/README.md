# shipping

Next.js 15 (App Router, SSR, `output: "standalone"`) app of the delivery arm "Chuồn Chuồn", on its own host. Staff see every parcel and move one or many of them. It owns no business capability, no database and no topics; the gateway enforces every permission on the data.

Status: port `:3004`. Stack: React 19, Tailwind 3, Connect-ES, the `@fe-platform/{tokens,ui,contract,gateway-server,session}` workspace packages, Biome, Vitest.

## 1. Contract

**Serves** (HTTP only):

| Surface | What | Authorization |
|---|---|---|
| `/` | Redirects to `/login`, `/change-password`, `/overview` or `/forbidden` | none |
| `/login` | Sign-in without registration. Takes `?next=<path>` or `?returnUrl=`, both checked by `safeReturnUrl` | public |
| `/change-password` | Forced change of a one-time password. It comes before the permission check, because such a session has no scope yet | the restricted session |
| `/forbidden` | "Không có quyền" with a logout button | none |
| `/overview` | "Tổng quan": parcels per state, late, stuck, delivered today (`GetParcelStats`); each number opens the list, "delivered today" the tab of delivered parcels | `shipment.view` |
| `/parcels` | "Kiện hàng": a filter per state with "Xóa lọc"; province, creation day, late, stuck and exact code or order id filters; a shop is filtered by following its name, which keeps the other filters; 50 per page with first, previous and next (`ListParcels`, `?cursor=`); one move for the selected parcels, offering only the moves that all of them have (`MoveParcels`) | `shipment.view`; moves need `shipment.edit` |
| `/parcels/[code]` | "Chi tiết kiện": the parcel and its history with reason, note and actor (`GetParcel`); a back link to the list it was opened from; one button per entry of `allowed_moves` (`MoveParcel`); receiver and items of the order (`GetDeliveryDetails`, apart from the parcel, "Chưa tải được địa chỉ" when it fails). Each load writes an audit row | `shipment.view`; moves need `shipment.edit` |
| `/incidents` | "Sự cố": failed deliveries with "Giao lại" and "Hoàn về shop", stuck parcels, lost and damaged parcels (three `ListParcels` calls, 50 each) | `shipment.view`; moves need `shipment.edit` |

**Frames**: the menu (`WorkNav`) marks the current page and keeps its folded state in the cookie `work_nav_folded`; rows are blocks on a phone; a failed read offers "Thử lại"; shop names come from `BatchGetShops`, and the id is shown when that read fails or takes over 800 ms. On a phone the state filters are one scrolling row.

**Moves**: the app never computes what is allowed; it draws `allowed_moves`. Every move opens a dialog; a final state says that it cannot be undone; a failed delivery and a cancel ask for a reason; the note has at most 200 characters. The request (key, target state, expected version, reason, note) is fixed when it is first sent, and "Thử lại" sends it unchanged. Editing the reason or the note, or opening the dialog again, makes a new key. A refusal of the server is shown in words of `@fe-platform/contract/views/parcels`. When `MoveParcels` fails as a whole, the screen says that some parcels may have moved.

**Session** (`@fe-platform/session`, preset `shipping`): cookies `shipping_session` and `shipping_refresh`, `sameSite=strict`, 30 minutes and 8 hours, `__Host-` prefix when the request is secure, and the flag `<access cookie>.mcp` for a forced password change. No hand-off from or to another app. When the server refuses a session that the cookie still shows as usable, the app sends the browser to `/login?expired=1`, which shows the form; a password change that cannot keep the session clears the cookies first.

**Privacy**: every page sends `X-Robots-Tag: noindex, nofollow` and declares `referrer: no-referrer`. The access log writes `/parcels/[code]` and never the query. The return path of the sign-in drops `search`, which can hold an order id.

**Consumes**: only `gateway` (`GATEWAY_URL`), through `src/lib/clients.ts` (server only): `AuthService`, `LogisticsService`, `OrderService.GetDeliveryDetails` and `ShopService.BatchGetShops`.

## 2. Events

None.

## 3. Run

```bash
npm ci --ignore-scripts   # once, from the repository root
cd apps/shipping
npm run proto          # generates the client in packages/web/contract (gitignored)
npm run dev            # http://localhost:3004
npm run check          # biome + tsc + token lint + boundaries + vitest
npm run build
docker build -t agora-shipping:local -f Dockerfile ../..   # context is the repository root
```

| Variable | Read at | Default | Meaning |
|---|---|---|---|
| `GATEWAY_URL` | runtime | `http://127.0.0.1:8080` | Gateway base URL for server-side calls |
| `NEXT_PUBLIC_GATEWAY_URL` | build | `http://localhost:8080` | Gateway origin allowed in the CSP `connect-src` |
| `TRUSTED_PROXY_HOPS` | runtime | `1` | Reverse proxies in front of this server, for the client IP sent at login |
| `COOKIE_SECURE` | runtime | unset | `true` forces `Secure` and the `__Host-` prefix on the cookies (TLS environments only) |

Checks: `npm run check`, which the CI runs; `npm run build` runs with the image after the merge.

## 4. Spec and verification

- OpenSpec changes `shipping-app` and `shipping-frames`.
- Feature manifest: `FEATURES.yaml` in this directory.

## 5. Known gaps

- The e2e scenario `admin/shipping_app.feature` exists and has not run yet.
- The parcel page has no sender. `order` answers an address only while the order is SHIPPED, so a parcel of a completed order shows "Chưa tải được địa chỉ".
