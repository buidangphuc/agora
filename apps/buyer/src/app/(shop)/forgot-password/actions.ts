"use server";

import { requestPasswordReset } from "@/lib/gateway/account";

import { ACCOUNT_FIELD } from "./field";

export interface RequestResetState {
  status: "idle" | "missing" | "sent" | "failed";
  account: string;
}

export async function requestResetAction(
  _prev: RequestResetState,
  formData: FormData,
): Promise<RequestResetState> {
  const account = String(formData.get(ACCOUNT_FIELD.name) ?? "").trim();
  if (account === "") return { status: "missing", account };
  try {
    await requestPasswordReset(account);
    return { status: "sent", account };
  } catch {
    return { status: "failed", account };
  }
}
