import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export interface AccountEmail {
  email: string;
  pendingEmail: string;
}

export async function getMyEmail(): Promise<AccountEmail> {
  const res = await makeClients(getToken()).auth.getMyAccount({});
  return { email: res.email, pendingEmail: res.pendingEmail };
}

export async function setMyEmail(
  email: string,
  currentPassword: string,
): Promise<void> {
  await makeClients(getToken()).auth.setMyEmail({ email, currentPassword });
}

export async function resendEmailVerification(): Promise<void> {
  await makeClients(getToken()).auth.resendEmailVerification({});
}

export async function confirmEmail(token: string): Promise<void> {
  await makeClients().auth.confirmEmail({ token });
}

export async function requestPasswordReset(username: string): Promise<void> {
  await makeClients().auth.requestPasswordReset({ username });
}

export async function resetPassword(
  token: string,
  newPassword: string,
): Promise<void> {
  await makeClients().auth.resetPassword({ token, newPassword });
}
