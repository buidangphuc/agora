import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it, vi } from "vitest";

import { redeemReferral } from "@/lib/gateway/referral";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { refusalsVi } from "@fe-platform/contract/views/labels/refusals.vi";

import { redeemReferralAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/referral", () => ({
  getMyReferral: vi.fn(),
  redeemReferral: vi.fn(),
}));
vi.mock("@/lib/gateway/sharing", () => ({
  createShareLink: vi.fn(),
  deleteShareLink: vi.fn(),
}));

interface RefusalRow {
  domain: string;
  reason: string;
  code: keyof typeof Code;
  audience: string[];
}

const table: RefusalRow[] = JSON.parse(
  readFileSync(
    join(
      __dirname,
      "../../../../../../contracts/testdata/refusal-reasons.json",
    ),
    "utf8",
  ),
);
const rows = table.filter(
  (row) => row.domain === "referral" && row.audience.includes("buyer"),
);

describe("refusal reasons referral sends to a buyer", () => {
  it("are a non-empty set", () => {
    expect(rows.length).toBeGreaterThan(0);
  });

  it.each(rows)("$reason has its own Vietnamese text", async (row) => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("raw server text", Code[row.code], undefined, [
        new ErrorInfo({ reason: row.reason, domain: row.domain }),
      ]),
    );
    const res = await redeemReferralAction("ABC123");
    const words = refusalsVi[`referral/${row.reason}`];
    expect(res).toEqual({
      ok: false,
      error: Array.isArray(words) ? words.at(-1) : words,
    });
  });
});
