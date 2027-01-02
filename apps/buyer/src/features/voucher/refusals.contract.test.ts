import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it, vi } from "vitest";

import { saveVoucher } from "@/lib/gateway/promotion";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { saveVoucherAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({
  previewVoucher: vi.fn(),
  saveVoucher: vi.fn(),
  unsaveVoucher: vi.fn(),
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
const rows = table.filter(
  (row) =>
    row.domain === "promotion.platform" && row.audience.includes("buyer"),
);

describe("refusal reasons promotion sends to a buyer", () => {
  it.each(rows)("$reason has a Vietnamese text", async (row) => {
    vi.mocked(saveVoucher).mockRejectedValue(
      new ConnectError("raw server text", Code[row.code], undefined, [
        new ErrorInfo({ reason: row.reason, domain: row.domain }),
      ]),
    );
    const res = await saveVoucherAction("v1");
    const text = res.ok ? "" : res.error;
    vi.mocked(saveVoucher).mockRejectedValue(
      new ConnectError("raw server text", Code.Internal),
    );
    const unknown = await saveVoucherAction("v1");
    expect(text).toMatch(/[Vv]oucher|[Mm]ã/);
    expect(text).not.toBe(unknown.ok ? "" : unknown.error);
    expect(text).not.toContain("raw server text");
  });
});
