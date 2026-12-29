import type { Metadata } from "next";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Result } from "@fe-platform/ui/adapters/Result";

import { customerHref } from "@/domain/customer";
import { CustomerView } from "@/features/admin/CustomerView";
import { OrderForbidden } from "@/features/orders/OrderRefusal";
import { listDisputesOfUser } from "@/lib/gateway/disputes";
import { listStaffOrders } from "@/lib/gateway/orders";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { listUsers } from "@/lib/gateway/users";

export const metadata: Metadata = {
  title: "Khách hàng",
  referrer: "no-referrer",
};

export const dynamic = "force-dynamic";

const MAX_ID = 64;

function decode(raw: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    return "";
  }
}

async function readAccount(userId: string) {
  const res = await listUsers({ query: userId }, "");
  if (res.status !== "ok") return res.status;
  return res.users.find((u) => u.id === userId) ?? null;
}

async function readOrders(userId: string) {
  const res = await listStaffOrders({ buyerId: userId }, "");
  if (!("rows" in res)) return res.status;
  return { rows: res.rows, more: res.nextCursor !== "" };
}

async function readDisputes(userId: string) {
  const res = await listDisputesOfUser(userId);
  if (res.status !== "ok") return res.status;
  return { rows: res.disputes, more: res.nextCursor !== "" };
}

function shown<T extends object | null | undefined>(v: T | string) {
  if (typeof v !== "string") return v;
  return v === "forbidden" ? "forbidden" : "unavailable";
}

export default async function CustomerPage({
  params,
}: {
  params: Promise<{ userId: string }>;
}) {
  const userId = decode((await params).userId);
  const principal = getPrincipal();
  if (!principal || !getToken()) {
    redirectGuestToLogin(customerHref(userId), {});
    return null;
  }
  const can = (scope: string) => principal.scopes.includes(scope);
  if (!can("user.view") && !can("order.view") && !can("dispute.view"))
    return <OrderForbidden />;
  if (!userId || userId.length > MAX_ID)
    return <Result status="404" title="Không tìm thấy khách hàng" />;

  const [account, orders, disputes] = await Promise.all([
    can("user.view") ? readAccount(userId) : undefined,
    can("order.view") ? readOrders(userId) : undefined,
    can("dispute.view") ? readDisputes(userId) : undefined,
  ]);
  if ([account, orders, disputes].includes("unauthenticated")) {
    redirectGuestToLogin(customerHref(userId), {});
    return null;
  }
  return (
    <CustomerView
      userId={userId}
      account={shown(account)}
      orders={shown(orders)}
      disputes={shown(disputes)}
    />
  );
}
