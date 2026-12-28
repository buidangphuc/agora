"use server";

import { revalidatePath } from "next/cache";

import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  type OrderErrorStatus,
  completeOrder,
  createShipment,
  forceCancelOrder,
  updateReturnStatus,
} from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";

import { orderHref } from "./domain/orderFilters";
import type { ReturnDecision } from "./domain/orderRules";

export type OrderActionResult =
  | { ok: true; data: { message: string } }
  | { ok: false; error: string };

const PERM = "Bạn không có quyền thực hiện thao tác này.";
const INVALID = "Dữ liệu không hợp lệ.";
const QUEUE = "/admin/returns";

const FAILED: Record<Exclude<OrderErrorStatus, "unauthenticated">, string> = {
  forbidden: PERM,
  not_found: "Không tìm thấy đơn hoặc yêu cầu trả hàng này.",
  refused:
    "Trạng thái hiện tại không cho phép thao tác này. Hãy tải lại trang.",
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
};

const DECISIONS: Record<
  ReturnDecision,
  { status: ReturnStatus; message: string }
> = {
  approve: { status: ReturnStatus.APPROVED, message: "Đã duyệt trả hàng." },
  reject: { status: ReturnStatus.REJECTED, message: "Đã từ chối trả hàng." },
  refunded: {
    status: ReturnStatus.REFUNDED,
    message: "Đã ghi nhận hoàn tiền.",
  },
  settled: {
    status: ReturnStatus.SETTLED_OUTSIDE,
    message: "Đã ghi nhận hoàn tiền ngoài hệ thống.",
  },
};

async function run<T extends { status: "ok" } | { status: OrderErrorStatus }>(
  permission: string,
  path: string,
  valid: boolean,
  send: () => Promise<T>,
  message: (result: Extract<T, { status: "ok" }>) => string,
): Promise<OrderActionResult> {
  const { principal, allowed } = requirePermission(permission);
  if (!principal) return redirectGuestToLogin(path, {});
  if (!allowed) return { ok: false, error: PERM };
  if (!valid) return { ok: false, error: INVALID };
  const result = await send();
  if (result.status === "unauthenticated")
    return redirectGuestToLogin(path, {});
  if (result.status !== "ok") {
    return { ok: false, error: FAILED[result.status] };
  }
  revalidatePath(path);
  return {
    ok: true,
    data: { message: message(result as Extract<T, { status: "ok" }>) },
  };
}

const text = (v: unknown, max = 128): v is string =>
  typeof v === "string" && v.length > 0 && v.length <= max;

export async function createShipmentAction(
  orderId: string,
  carrier: string,
  trackingCode: string,
): Promise<OrderActionResult> {
  return run(
    "order.edit",
    orderHref(String(orderId)),
    text(orderId) &&
      text(carrier, 64) &&
      typeof trackingCode === "string" &&
      trackingCode.length <= 128,
    () => createShipment(orderId, carrier, trackingCode.trim()),
    () => "Đã tạo vận đơn.",
  );
}

export async function completeOrderAction(
  orderId: string,
): Promise<OrderActionResult> {
  return run(
    "order.edit",
    orderHref(String(orderId)),
    text(orderId),
    () => completeOrder(orderId),
    () => "Đã đánh dấu hoàn thành.",
  );
}

export async function forceCancelAction(
  orderId: string,
): Promise<OrderActionResult> {
  return run(
    "order.force_cancel",
    orderHref(String(orderId)),
    text(orderId),
    () => forceCancelOrder(orderId),
    (r) =>
      "released" in r && r.released
        ? "Đơn đã được hủy và tồn kho đã hoàn trả."
        : "Đơn đã được hủy; tồn kho sẽ được hoàn trả sau.",
  );
}

export async function decideReturnAction(
  returnId: string,
  decision: ReturnDecision,
): Promise<OrderActionResult> {
  const chosen = Object.hasOwn(DECISIONS, decision)
    ? DECISIONS[decision]
    : undefined;
  return run(
    "return.decide",
    QUEUE,
    text(returnId) && chosen !== undefined,
    () =>
      updateReturnStatus(returnId, chosen?.status ?? ReturnStatus.UNSPECIFIED),
    () => chosen?.message ?? "",
  );
}
