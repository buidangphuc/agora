"use server";

import { read, wordsFor } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import {
  type CodFlagOutcomeName,
  type ResolveCodFlagStatus,
  resolveCodFlag,
} from "@/lib/gateway/codFlags";
import { requirePermission } from "@/lib/gateway/permission";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { codFlagNoteError } from "./domain/codFlagParams";

export type ResolveCodFlagActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; handled?: true };

const PATH = "/admin/cod-flags";
const PERM = NO_PERMISSION;
const REFUSED = "Dữ liệu không hợp lệ; cảnh báo không thay đổi.";

const DONE: Record<CodFlagOutcomeName, string> = {
  DISMISSED: "Đã bỏ qua cảnh báo.",
  ACTIONED: "Đã ghi nhận cảnh báo là đã xử lý.",
};

const FAILED: Record<
  Exclude<ResolveCodFlagStatus, "ok" | "handled" | "unauthenticated">,
  string
> = {
  refused: REFUSED,
  not_found: "Không tìm thấy cảnh báo này.",
  forbidden: PERM,
  unavailable:
    "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
  unknown: "Chưa nhận được kết quả. Vui lòng tải lại trang.",
};

export async function resolveCodFlagAction(
  id: string,
  outcome: CodFlagOutcomeName,
  note: string,
): Promise<ResolveCodFlagActionResult> {
  const { principal, allowed } = requirePermission("cod_flag.decide");
  if (!principal) return redirectGuestToLogin(PATH, {});
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof id !== "string" ||
    !id ||
    typeof note !== "string" ||
    !Object.hasOwn(DONE, outcome)
  ) {
    return { ok: false, error: REFUSED };
  }
  const invalid = codFlagNoteError(note);
  if (invalid) return { ok: false, error: invalid };

  const { status, words } = read(
    await resolveCodFlag(id, outcome, note.trim()),
  );
  if (status === "unauthenticated") return redirectGuestToLogin(PATH, {});
  if (status === "ok") revalidatePath(PATH);
  if (status === "ok") return { ok: true, message: DONE[outcome] };
  if (status === "handled")
    return {
      ok: false,
      handled: true,
      error: words ?? wordsFor("order/COD_FLAG_NOT_OPEN"),
    };
  return { ok: false, error: words ?? FAILED[status] };
}
