"use server";

import { Code, ConnectError } from "@connectrpc/connect";

import { confirmEmail } from "@/lib/gateway/account";
import { errorReason } from "@fe-platform/contract/errors";

import type { ConfirmOutcome } from "./outcome";

export async function confirmEmailAction(
  token: string,
): Promise<ConfirmOutcome> {
  try {
    await confirmEmail(token);
    return "confirmed";
  } catch (err) {
    if (errorReason(err, "identity") === "EMAIL_TAKEN") return "taken";
    return err instanceof ConnectError && err.code === Code.InvalidArgument
      ? "invalid"
      : "failed";
  }
}
