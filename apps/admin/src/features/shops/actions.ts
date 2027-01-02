"use server";

import { read } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { isReason, noteError } from "@/domain/reasonCodes";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { ShopSuspensionReason } from "@fe-platform/contract/platform/shop/v1/shop_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type SetShopSuspensionStatus,
  setShopSuspension,
} from "@/lib/gateway/shops";

import { SHOPS_PATH } from "./domain/shopParams";

export type ShopActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PERM = NO_PERMISSION;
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
  code: ShopSuspensionReason,
  note: string,
): Promise<ShopActionResult> {
  const { principal, allowed } = requirePermission("shop.suspend");
  if (!principal) return redirectGuestToLogin(SHOPS_PATH, {});
  if (!allowed) return { ok: false, error: PERM };
  if (
    typeof shopId !== "string" ||
    !shopId ||
    typeof suspended !== "boolean" ||
    typeof note !== "string" ||
    (suspended && !isReason(ShopSuspensionReason, code))
  ) {
    return { ok: false, error: INVALID };
  }
  const invalid = suspended
    ? noteError(
        note,
        code === ShopSuspensionReason.OTHER,
        FIELD_LIMITS["shop.suspend_note"].max,
      )
    : null;
  if (invalid) return { ok: false, error: invalid };

  const { status, words } = read(
    await setShopSuspension(
      shopId,
      suspended,
      suspended ? code : ShopSuspensionReason.UNSPECIFIED,
      suspended ? note.trim() : "",
    ),
  );
  if (status === "unauthenticated") return redirectGuestToLogin(SHOPS_PATH, {});
  if (status !== "ok") return { ok: false, error: words ?? FAILED[status] };
  revalidatePath(SHOPS_PATH);
  return {
    ok: true,
    message: suspended ? "Đã tạm dừng cửa hàng." : "Đã bỏ tạm dừng cửa hàng.",
  };
}
