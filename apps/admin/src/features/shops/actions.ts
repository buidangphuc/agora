"use server";

import { read } from "@/lib/gateway/words";
import { revalidatePath } from "next/cache";

import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type SetShopSuspensionStatus,
  setShopSuspension,
} from "@/lib/gateway/shops";

import { SHOPS_PATH, shopReasonError } from "./domain/shopParams";

export type ShopActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PERM = "Bạn không có quyền thực hiện thao tác này.";
const INVALID = "Dữ liệu không hợp lệ; cửa hàng không thay đổi.";

const FAILED: Record<
  Exclude<SetShopSuspensionStatus, "ok" | "unauthenticated">,
  string
> = {
  refused: INVALID,
  not_found: "Không tìm thấy cửa hàng này.",
  forbidden: PERM,
  unavailable:
    "Hệ thống cửa hàng hoặc nhật ký kiểm toán đang gián đoạn; cửa hàng không thay đổi.",
  unknown: "Chưa nhận được kết quả. Vui lòng tải lại trang.",
};

export async function setShopSuspensionAction(
  shopId: string,
  suspended: boolean,
  reason: string,
): Promise<ShopActionResult> {
  const { principal, allowed } = requirePermission("shop.suspend");
  if (!principal) return redirectGuestToLogin(SHOPS_PATH, {});
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof shopId !== "string" ||
    !shopId ||
    typeof suspended !== "boolean" ||
    typeof reason !== "string"
  ) {
    return { ok: false, error: INVALID };
  }
  const invalid = suspended ? shopReasonError(reason) : null;
  if (invalid) return { ok: false, error: invalid };

  const { status, words } = read(
    await setShopSuspension(shopId, suspended, suspended ? reason.trim() : ""),
  );
  if (status === "unauthenticated") return redirectGuestToLogin(SHOPS_PATH, {});
  if (status !== "ok") return { ok: false, error: words ?? FAILED[status] };
  revalidatePath(SHOPS_PATH);
  return {
    ok: true,
    message: suspended ? "Đã tạm dừng cửa hàng." : "Đã bỏ tạm dừng cửa hàng.",
  };
}
