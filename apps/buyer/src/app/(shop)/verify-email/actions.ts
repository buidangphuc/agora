"use server";

import { Code, ConnectError } from "@connectrpc/connect";

import { confirmEmail } from "@/lib/gateway/account";

export type ConfirmOutcome = "confirmed" | "invalid" | "failed";

export async function confirmEmailAction(
  token: string,
): Promise<ConfirmOutcome> {
  try {
    await confirmEmail(token);
    return "confirmed";
  } catch (err) {
    return err instanceof ConnectError && err.code === Code.InvalidArgument
      ? "invalid"
      : "failed";
  }
}
