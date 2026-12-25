import "server-only";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 2000;

export async function getAccountName(): Promise<string> {
  try {
    const account = await makeClients(getToken()).auth.getMyAccount(
      {},
      { timeoutMs: TIMEOUT_MS },
    );
    return account.displayName.trim();
  } catch {
    return "";
  }
}
