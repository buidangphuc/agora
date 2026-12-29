import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "@/lib/gateway/client";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { changePasswordAction } from "@/features/auth/changePasswordActions";

import { resolveCodFlagAction } from "./codFlagActions";
import { completePayoutAction } from "./payoutActions";
import { retryRefundAction } from "./refundActions";

vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({
    id: "a1",
    name: "root",
    scopes: ["payout.decide", "refund.decide", "cod_flag.decide"],
  }),
  getToken: () => "test-token",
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
const rows = table.filter((row) => row.audience.includes("admin"));

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({ reason: row.reason, domain: row.domain }),
  ]);

async function payoutText(err: ConnectError) {
  const resolvePayout = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    payment: { resolvePayout },
  } as never);
  const res = await completePayoutAction("p1");
  return res.ok ? "" : res.error;
}

async function refundText(err: ConnectError) {
  const resolveProviderRefund = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    payment: { resolveProviderRefund },
  } as never);
  const res = await retryRefundAction("r1");
  return res.ok ? "" : res.error;
}

async function flagText(err: ConnectError) {
  const resolveSellerCodFlag = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    order: { resolveSellerCodFlag },
  } as never);
  const res = await resolveCodFlagAction("f1", "DISMISSED", "ghi chú");
  return res.ok ? "" : res.error;
}

async function passwordText(err: ConnectError) {
  const changePassword = vi.fn().mockRejectedValue(err);
  vi.mocked(makeClients).mockReturnValue({
    auth: { changePassword },
  } as never);
  const res = await changePasswordAction({
    oldPassword: "old-pw",
    newPassword: "new-pw",
    confirmPassword: "new-pw",
  });
  return res.ok ? "" : (res.fieldErrors?.oldPassword ?? res.error);
}

const shownBy: Record<string, (err: ConnectError) => Promise<string>> = {
  payment: payoutText,
  order: flagText,
  identity: passwordText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons the services send to an admin", () => {
  it("come from the payment service, the order service and identity", () => {
    expect(new Set(rows.map((row) => row.domain))).toEqual(
      new Set(["payment", "order", "identity"]),
    );
  });

  it.each(rows)("$reason has its own text", async (row) => {
    const shown = row.reason.startsWith("REFUND_")
      ? refundText
      : shownBy[row.domain];
    const text = await shown(refused(row));
    const unknown = await shown(refused({ ...row, reason: "NEW" }));
    expect(text).not.toBe("");
    expect(text).not.toBe(unknown);
    expect(text).not.toContain("raw server text");
  });
});
