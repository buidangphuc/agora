import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export interface Account {
  phone: string;
  displayName: string;
  email: string;
  pendingEmail: string;
}

export async function getMyAccount(): Promise<Account> {
  const res = await makeClients(getToken()).auth.getMyAccount({});
  return {
    phone: res.phone,
    displayName: res.displayName,
    email: res.email,
    pendingEmail: res.pendingEmail,
  };
}

export async function updateMyProfile(displayName: string): Promise<string> {
  const res = await makeClients(getToken()).auth.updateMyProfile({
    displayName,
  });
  return res.displayName;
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

export async function requestPasswordReset(identifier: string): Promise<void> {
  await makeClients().auth.requestPasswordReset({ identifier });
}

export async function resetPassword(
  token: string,
  newPassword: string,
): Promise<void> {
  await makeClients().auth.resetPassword({ token, newPassword });
}
