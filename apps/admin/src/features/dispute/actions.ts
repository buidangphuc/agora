"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { awardError } from "@/features/dispute/domain/award";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  type DisputeRulingName,
  type DisputeStatusName,
  type ViewDispute,
  resolveDispute,
} from "@/lib/gateway/disputes";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

const TRANSITION_ERROR = "Không thể chuyển khiếu nại sang trạng thái này.";
const AUDIT_ERROR =
  "Hệ thống kiểm toán tạm thời không khả dụng. Chưa có thay đổi nào được lưu.";
const TIMEOUT_ERROR =
  "Chưa rõ thao tác đã được lưu hay chưa. Vui lòng tải lại trang để xem trạng thái hiện tại.";
const NO_PERMISSION_ERROR = NO_PERMISSION;

export async function resolveDisputeAction(input: {
  disputeId: string;
  status: Exclude<DisputeStatusName, "OPEN">;
  resolution: string;
  ruling?: Exclude<DisputeRulingName, "">;
  awardedValue?: number;
}): Promise<ActionResult<ViewDispute>> {
  const { principal, allowed } = requirePermission("dispute.decide");
  if (!principal) return redirectGuestToLogin("/admin/disputes");
  if (!allowed) return fail(NO_PERMISSION_ERROR);

  let res: Awaited<ReturnType<typeof resolveDispute>>;
  try {
    res = await resolveDispute({
      ...input,
      awardedValue:
        input.ruling === "BUYER_FAVOUR" ? (input.awardedValue ?? 0) : 0,
    });
  } catch {
    return fail(AUDIT_ERROR);
  }
  switch (res.status) {
    case "ok":
      revalidatePath("/admin/disputes");
      return ok(res.dispute);
    case "timeout":
      revalidatePath("/admin/disputes");
      return fail(TIMEOUT_ERROR);
    case "award_invalid":
      return fail(res.words ?? awardError(res.limit, res.fixed));
    case "unavailable":
      return fail(AUDIT_ERROR);
    case "unauthenticated":
      return redirectGuestToLogin("/admin/disputes");
    default:
      return fail(res.words ?? TRANSITION_ERROR);
  }
}
