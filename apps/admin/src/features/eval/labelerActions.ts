"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { createLabeler } from "@/lib/gateway/eval";
import { requirePermission } from "@/lib/gateway/permission";
import { validateIdentifier } from "@fe-platform/session/credentials";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type CreateLabelerActionResult =
  | { ok: true; data: { identifier: string; oneTimePassword: string } }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

const PATH = "/admin/eval/labelers";
const IDENTIFIER_ERROR = "Vui lòng nhập số điện thoại hoặc email hợp lệ.";
const GENERAL_ERROR = "Không tạo được tài khoản";

const fieldFail = (
  fieldErrors: Record<string, string>,
): CreateLabelerActionResult => ({
  ok: false,
  error: "Dữ liệu không hợp lệ",
  fieldErrors,
});

export async function createLabelerAction(input: {
  identifier: string;
}): Promise<CreateLabelerActionResult> {
  const { principal, allowed } = requirePermission("staff.manage");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return { ok: false, error: NO_PERMISSION };

  const identifier = input?.identifier;
  if (typeof identifier !== "string" || validateIdentifier(identifier)) {
    return fieldFail({ identifier: IDENTIFIER_ERROR });
  }

  let res: Awaited<ReturnType<typeof createLabeler>>;
  try {
    res = await createLabeler({ identifier });
  } catch {
    res = { status: "unavailable" };
  }
  if (res.status !== "already_exists" && "words" in res && res.words) {
    return { ok: false, error: res.words };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        data: { identifier, oneTimePassword: res.oneTimePassword },
      };
    case "already_exists":
      return fieldFail({
        identifier: res.words ?? "Tài khoản đã tồn tại",
      });
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return { ok: false, error: NO_PERMISSION };
    case "invalid":
      return res.field
        ? fieldFail({ [res.field]: IDENTIFIER_ERROR })
        : { ok: false, error: GENERAL_ERROR };
    default:
      return { ok: false, error: GENERAL_ERROR };
  }
}
