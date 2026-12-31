import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it, vi } from "vitest";

import { redeemReferral } from "@/lib/gateway/referral";
import { ErrorInfo } from "@fe-platform/contract/errors";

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

const TEXTS: Record<string, string> = {
  SELF_REFERRAL: "Bạn không thể dùng mã giới thiệu của chính mình.",
  ALREADY_REDEEMED: "Bạn đã nhập mã giới thiệu trước đó.",
  NOT_ELIGIBLE:
    "Chỉ tài khoản mới chưa có đơn hàng hoàn tất mới được nhập mã giới thiệu.",
  REFERRER_CAPPED: "Mã giới thiệu này đã đạt giới hạn phần thưởng.",
};

describe("refusal reasons referral sends to a buyer", () => {
  it("are the ones this app has a text for", () => {
    expect(rows.map((row) => row.reason).sort()).toEqual(
      Object.keys(TEXTS).sort(),
    );
  });

  it.each(rows)("$reason has its own Vietnamese text", async (row) => {
    vi.mocked(redeemReferral).mockRejectedValue(
      new ConnectError("raw server text", Code[row.code], undefined, [
        new ErrorInfo({ reason: row.reason, domain: row.domain }),
      ]),
    );
    await expect(redeemReferralAction("ABC123")).resolves.toEqual({
      ok: false,
      error: TEXTS[row.reason],
    });
  });
});
