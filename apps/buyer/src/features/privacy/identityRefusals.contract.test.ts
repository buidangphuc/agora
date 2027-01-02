import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { requestResetAction } from "@/app/(shop)/forgot-password/actions";
import { ACCOUNT_FIELD } from "@/app/(shop)/forgot-password/field";
import { resetPasswordAction } from "@/app/(shop)/reset-password/actions";
import { confirmEmailAction } from "@/app/(shop)/verify-email/actions";
import { REFUSED_TEXT } from "@/app/(shop)/verify-email/outcome";
import { resendEmailAction, setEmailAction } from "@/features/account/actions";
import { createAddressAction } from "@/features/address/actions";
import { loginAction, registerAction } from "@/features/auth/actions";
import {
  confirmEmail,
  requestPasswordReset,
  resendEmailVerification,
  resetPassword,
  setMyEmail,
} from "@/lib/gateway/account";
import { createAddress } from "@/lib/gateway/addresses";
import { makeClients } from "@/lib/gateway/client";
import { cancelDeletion, requestDeletion } from "@/lib/gateway/privacy";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { cancelDeletionAction, requestDeletionAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/addresses", () => ({ createAddress: vi.fn() }));
vi.mock("@/lib/gateway/account", () => ({
  requestPasswordReset: vi.fn(),
  resetPassword: vi.fn(),
  updateMyProfile: vi.fn(),
  confirmEmail: vi.fn(),
  setMyEmail: vi.fn(),
  resendEmailVerification: vi.fn(),
}));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/privacy", () => ({
  cancelDeletion: vi.fn(),
  requestDeletion: vi.fn(),
}));

interface RefusalRow {
  domain: string;
  reason: string;
  code: keyof typeof Code;
  audience: string[];
}

const table: RefusalRow[] = JSON.parse(
  readFileSync(
    join(__dirname, "../../../../../contracts/testdata/refusal-reasons.json"),
    "utf8",
  ),
);
const shownRows = table.filter(
  (row) => row.domain === "identity" && row.audience.includes("buyer"),
);
const SILENT = "HANDOFF_LIMIT";
const rows = shownRows.filter((row) => row.reason !== SILENT);

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({ reason: row.reason, domain: row.domain }),
  ]);

async function registerText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    auth: { register: vi.fn().mockRejectedValue(err) },
  } as never);
  const form = new FormData();
  for (const [name, value] of Object.entries({
    phone: "0912345678",
    email: "alice@example.com",
    password: "pass1234",
    acceptTerms: "on",
    acceptPrivacy: "on",
  })) {
    form.set(name, value);
  }
  const res = await registerAction({ ok: false }, form);
  return res.fields?.email ?? res.error ?? "";
}

async function emailText(err: ConnectError) {
  vi.mocked(setMyEmail).mockRejectedValue(err);
  const res = await setEmailAction("alice@example.com", "pw");
  return res.ok ? "" : res.error;
}

async function loginText(err: ConnectError) {
  vi.mocked(makeClients).mockReturnValue({
    auth: { login: vi.fn().mockRejectedValue(err) },
  } as never);
  const form = new FormData();
  form.set("identifier", "0912345678");
  form.set("password", "pass1234");
  const res = await loginAction({ ok: false }, form);
  return res.error ?? "";
}

async function confirmText(err: ConnectError) {
  vi.mocked(confirmEmail).mockRejectedValue(err);
  const outcome = await confirmEmailAction("tok");
  return outcome === "confirmed" ? "" : REFUSED_TEXT[outcome];
}

async function deletionText(err: ConnectError) {
  vi.mocked(requestDeletion).mockRejectedValue(err);
  const res = await requestDeletionAction("pw");
  return res.ok ? "" : res.error;
}

async function resendText(err: ConnectError) {
  vi.mocked(resendEmailVerification).mockRejectedValue(err);
  const res = await resendEmailAction();
  return res.ok ? "" : res.error;
}

async function cancelText(err: ConnectError) {
  vi.mocked(cancelDeletion).mockRejectedValue(err);
  const res = await cancelDeletionAction();
  return res.ok ? "" : res.error;
}

async function resetText(err: ConnectError) {
  vi.mocked(resetPassword).mockRejectedValue(err);
  const outcome = await resetPasswordAction("tok", "pass1234");
  return typeof outcome === "object" ? outcome.refused : outcome;
}

async function forgotText(err: ConnectError) {
  vi.mocked(requestPasswordReset).mockRejectedValue(err);
  const form = new FormData();
  form.set(ACCOUNT_FIELD.name, "0912345678");
  const res = await requestResetAction({ status: "idle", account: "" }, form);
  return res.error ?? res.status;
}

async function addressText(err: ConnectError) {
  vi.mocked(createAddress).mockRejectedValue(err);
  const form = new FormData();
  for (const [name, value] of Object.entries({
    recipientName: "An",
    phone: "0912345678",
    street: "1 Phố Huế",
    province: "1",
    wardCode: "00008",
  })) {
    form.set(name, value);
  }
  const res = await createAddressAction(form);
  return res.ok ? "" : res.error;
}

const shownBy: Record<string, (err: ConnectError) => Promise<string>> = {
  ACCOUNT_LOCKED: loginText,
  MAIL_LIMIT: emailText,
  NO_PENDING_DELETION: cancelText,
  NO_PENDING_EMAIL: resendText,
  PASSWORD_LENGTH_INVALID: resetText,
  RECIPIENT_NAME_INVALID: addressText,
  RESET_QUEUE_FULL: forgotText,
  STREET_INVALID: addressText,
  WORK_ACCOUNT_NOT_DELETABLE: deletionText,
  CURRENT_PASSWORD_WRONG: emailText,
  DISPLAY_NAME_INVALID: registerText,
  EMAIL_INVALID: registerText,
  EMAIL_TAKEN: confirmText,
  LOGIN_BACKOFF: loginText,
  PHONE_INVALID: registerText,
  PHONE_TAKEN: registerText,
  TERMS_OUTDATED: registerText,
  PRIVACY_POLICY_OUTDATED: registerText,
  OPEN_ORDERS: deletionText,
  OPEN_REFUNDS: deletionText,
  OPEN_RETURNS: deletionText,
  WALLET_BALANCE: deletionText,
  WALLET_DEBT: deletionText,
  PENDING_PAYOUTS: deletionText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons identity sends to a buyer", () => {
  it("are all shown somewhere, but the handoff one", () => {
    expect(shownRows.map((row) => row.reason).sort()).toEqual(
      [...Object.keys(shownBy), SILENT].sort(),
    );
  });

  it.each(rows)("$reason has its own text", async (row) => {
    const text = await shownBy[row.reason](refused(row));
    const unknown = await shownBy[row.reason](
      refused({ ...row, code: "Internal", reason: "NEW" }),
    );
    expect(text).not.toBe("");
    expect(text).not.toBe(unknown);
    expect(text).not.toContain("raw server text");
  });
});
