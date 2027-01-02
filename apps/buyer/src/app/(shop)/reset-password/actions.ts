"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { refusalText } from "@fe-platform/contract/views/refusals";

import { resetPassword } from "@/lib/gateway/account";

export type ResetOutcome = "reset" | "invalid" | "failed" | { refused: string };

export async function resetPasswordAction(
  token: string,
  newPassword: string,
): Promise<ResetOutcome> {
  try {
    await resetPassword(token, newPassword);
    return "reset";
  } catch (err) {
    const refused = refusalText(err, "buyer");
    if (refused) return { refused };
    return err instanceof ConnectError && err.code === Code.InvalidArgument
      ? "invalid"
      : "failed";
  }
}
