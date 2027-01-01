"use server";

import { revalidatePath } from "next/cache";

import {
  ReturnDecision as Decision,
  type ReturnRejectReason,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import {
  type OrderErrorStatus,
  closeCashClaim,
  decideReturn,
  forceCancelOrder,
  handOverOrder,
} from "@/lib/gateway/orders";
import { requirePermission } from "@/lib/gateway/permission";

import { orderHref } from "./domain/orderFilters";
import {
  REJECT_REASONS,
  type ReturnDecision,
  cashNoteError,
} from "./domain/orderRules";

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
  ship_from_unknown:
    "Chưa xác định được nơi gửi của đơn hàng này. Vui lòng liên hệ kỹ thuật.",
  tracking_code_not_accepted:
    "Không cần nhập mã vận đơn: mã được tạo khi giao hàng. Hãy tải lại trang.",
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
};

const DECISIONS: Record<
  ReturnDecision,
  { decision: Decision; message: string }
> = {
  approve: { decision: Decision.APPROVE, message: "Đã duyệt trả hàng." },
  reject: { decision: Decision.REJECT, message: "Đã từ chối trả hàng." },
  refund: {
    decision: Decision.REFUND_NOW,
    message: "Đã chấp nhận hoàn tiền.",
  },
};

function reloadReturns() {
  revalidatePath(QUEUE);
  revalidatePath("/admin/undos");
  revalidatePath("/admin/orders/[orderId]", "page");
}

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
    if (path === QUEUE) reloadReturns();
    return { ok: false, error: FAILED[result.status] };
  }
  if (path === QUEUE) reloadReturns();
  else revalidatePath(path);
  return {
    ok: true,
    data: { message: message(result as Extract<T, { status: "ok" }>) },
  };
}

const text = (v: unknown, max = 128): v is string =>
  typeof v === "string" && v.length > 0 && v.length <= max;

export async function handOverOrderAction(
  orderId: string,
): Promise<OrderActionResult> {
  return run(
    "order.edit",
    orderHref(String(orderId)),
    text(orderId),
    () => handOverOrder(orderId),
    (r) => `Đã bàn giao. Mã vận đơn: ${r.trackingNumber}.`,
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
  rejectReason?: ReturnRejectReason,
): Promise<OrderActionResult> {
  const chosen = Object.hasOwn(DECISIONS, decision)
    ? DECISIONS[decision]
    : undefined;
  return run(
    "return.decide",
    QUEUE,
    text(returnId) &&
      chosen !== undefined &&
      (decision !== "reject" ||
        REJECT_REASONS.includes(rejectReason as ReturnRejectReason)),
    () =>
      decision === "reject"
        ? decideReturn(returnId, Decision.REJECT, rejectReason)
        : decideReturn(returnId, chosen?.decision ?? Decision.UNSPECIFIED),
    () => chosen?.message ?? "",
  );
}

export async function closeCashClaimAction(
  returnId: string,
  note: string,
): Promise<OrderActionResult> {
  return run(
    "return.decide",
    QUEUE,
    text(returnId) && typeof note === "string" && !cashNoteError(note),
    () => closeCashClaim(returnId, note.trim()),
    () => "Đã đóng khoản tiền mặt.",
  );
}
