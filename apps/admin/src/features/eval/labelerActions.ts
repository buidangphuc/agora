"use server";

import { revalidatePath } from "next/cache";

import { createLabeler } from "@/lib/gateway/eval";
import { isAdmin } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type CreateLabelerActionResult =
  | { ok: true; data: { username: string; oneTimePassword: string } }
  | { ok: false; error: string; fieldErrors?: Record<string, string> };

const PATH = "/admin/eval/labelers";
const GENERAL_ERROR = "Không tạo được tài khoản";
const USERNAME_RULE = /^[a-z0-9._-]{3,64}$/;
const USERNAME_ERROR = "Tên đăng nhập gồm 3-64 ký tự a-z, 0-9, '.', '_', '-'";

const fieldFail = (
  fieldErrors: Record<string, string>,
): CreateLabelerActionResult => ({
  ok: false,
  error: "Dữ liệu không hợp lệ",
  fieldErrors,
});

export async function createLabelerAction(input: {
  username: string;
}): Promise<CreateLabelerActionResult> {
  const principal = getPrincipal();
  if (!principal) return redirectGuestToLogin(PATH);
  if (!isAdmin(principal)) return { ok: false, error: "Không có quyền" };

  const username = input?.username;
  if (typeof username !== "string" || !USERNAME_RULE.test(username)) {
    return fieldFail({ username: USERNAME_ERROR });
  }

  let res: Awaited<ReturnType<typeof createLabeler>>;
  try {
    res = await createLabeler({ username });
  } catch {
    res = { status: "unavailable" };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        data: { username, oneTimePassword: res.oneTimePassword },
      };
    case "already_exists":
      return fieldFail({ username: "Tài khoản đã tồn tại" });
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return { ok: false, error: "Không có quyền" };
    case "invalid":
      return res.field
        ? fieldFail({ [res.field]: USERNAME_ERROR })
        : { ok: false, error: GENERAL_ERROR };
    default:
      return { ok: false, error: GENERAL_ERROR };
  }
}
