"use server";

import { createReport } from "@/lib/gateway/reports";
import type { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { REPORT_REASONS } from "@fe-platform/contract/views/moderation";

export type ReportListingActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const MAX_NOTE = 500;

const fail = (error: string): ReportListingActionResult => ({
  ok: false,
  error,
});

const DOWN = "Chưa gửi được báo cáo. Vui lòng thử lại sau.";

export async function reportListingAction(
  listingId: string,
  reason: ModerationReason,
  note: string,
): Promise<ReportListingActionResult> {
  const n = note.trim();
  if (!REPORT_REASONS.includes(reason)) return fail("Vui lòng chọn lý do.");
  if (n.length > MAX_NOTE) return fail("Ghi chú tối đa 500 ký tự.");

  let res: Awaited<ReturnType<typeof createReport>>;
  try {
    res = await createReport(listingId, reason, n);
  } catch {
    res = { status: "unavailable" };
  }
  if (res.status !== "ok" && res.message) return fail(res.message);
  switch (res.status) {
    case "ok":
      return { ok: true, message: "Đã gửi báo cáo. Cảm ơn bạn." };
    case "failed_precondition":
      return fail("Bạn không thể báo cáo tin đăng của chính mình.");
    case "forbidden":
      return fail("Bạn không có quyền thực hiện thao tác này.");
    case "resource_exhausted":
      return fail(
        "Bạn đang có quá nhiều báo cáo chờ xử lý. Vui lòng thử lại sau khi các báo cáo được xử lý.",
      );
    case "unauthenticated":
      return fail("Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.");
    case "invalid":
      return fail("Dữ liệu không hợp lệ; báo cáo chưa được gửi.");
    default:
      return fail(DOWN);
  }
}
