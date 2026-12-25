"use server";

import { Code, ConnectError } from "@connectrpc/connect";

import { resetPassword } from "@/lib/gateway/account";

export type ResetOutcome = "reset" | "invalid" | "failed";

export async function resetPasswordAction(
  token: string,
  newPassword: string,
): Promise<ResetOutcome> {
  try {
    await resetPassword(token, newPassword);
    return "reset";
  } catch (err) {
    return err instanceof ConnectError && err.code === Code.InvalidArgument
      ? "invalid"
      : "failed";
  }
}
