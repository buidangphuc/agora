"use server";

import { revalidatePath } from "next/cache";

import { resolveReviewItem } from "@/lib/gateway/eval";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type ResolveReviewItemActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/listings";
const MAX_REASON = 2000;
const PERM = "Bạn không có quyền thực hiện thao tác này.";

const fail = (error: string): ResolveReviewItemActionResult => ({
  ok: false,
  error,
});

export async function resolveReviewItemAction(
  itemId: string,
  verdict: "pass" | "fail",
  reason: string,
): Promise<ResolveReviewItemActionResult> {
  const { principal, allowed } = requirePermission("eval.admin");
  if (!principal) redirectGuestToLogin(PATH);
  if (!allowed) return fail(PERM);
  if (!itemId || (verdict !== "pass" && verdict !== "fail")) {
    return fail("Dữ liệu không hợp lệ; mục không thay đổi.");
  }

  let sent = "";
  if (verdict === "fail") {
    sent = reason.trim();
    if (!sent) return fail("Cần nhập lý do");
    if ([...sent].length > MAX_REASON) return fail("Lý do tối đa 2000 ký tự.");
  }

  let res: Awaited<ReturnType<typeof resolveReviewItem>>;
  try {
    res = await resolveReviewItem({ itemId, verdict, reason: sent });
  } catch {
    res = { status: "unavailable" };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        message: verdict === "pass" ? "Đã duyệt." : "Đã từ chối.",
      };
    case "failed_precondition":
    case "not_found":
      revalidatePath(PATH);
      return { ok: true, message: res.words ?? "Mục đã được xử lý" };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(PERM);
    case "invalid":
      return fail(res.words ?? "Dữ liệu không hợp lệ; mục không thay đổi.");
    default:
      return fail("Chưa xử lý được mục này. Vui lòng thử lại sau.");
  }
}
