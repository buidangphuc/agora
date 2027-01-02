import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/gateway/promotion", () => ({
  previewVoucher: vi.fn(),
  saveVoucher: vi.fn(),
  unsaveVoucher: vi.fn(),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));

import {
  previewVoucher,
  saveVoucher,
  unsaveVoucher,
} from "@/lib/gateway/promotion";
import { revalidatePath } from "next/cache";
import * as actions from "./actions";

describe("buyer voucher actions", () => {
  it("Seller visiting the buyer voucher page sees no create form: createVoucherAction is not exported", () => {
    expect(Object.keys(actions)).not.toContain("createVoucherAction");
    expect(Object.keys(actions)).toContain("previewVoucherAction");
  });

  it("refuses a blank code with CODE_REQUIRED and makes no call", async () => {
    await expect(actions.previewVoucherAction("  ", 1000)).resolves.toEqual({
      valid: false,
      refusal: VoucherRefusal.CODE_REQUIRED,
      discountAmount: 0,
      voucherId: "",
    });
    expect(previewVoucher).not.toHaveBeenCalled();
  });
});

function refusal(code: Code, reason?: string) {
  return new ConnectError(
    "raw server text",
    code,
    undefined,
    reason ? [new ErrorInfo({ reason, domain: "promotion.platform" })] : [],
  );
}

describe("saving a voucher", () => {
  beforeEach(() => vi.clearAllMocks());

  it("saves and removes by id and renders the vouchers page again", async () => {
    await expect(actions.saveVoucherAction("v1")).resolves.toMatchObject({
      ok: true,
    });
    await expect(actions.unsaveVoucherAction("v1")).resolves.toMatchObject({
      ok: true,
    });
    expect(saveVoucher).toHaveBeenCalledWith("v1");
    expect(unsaveVoucher).toHaveBeenCalledWith("v1");
    expect(revalidatePath).toHaveBeenCalledTimes(2);
    expect(revalidatePath).toHaveBeenCalledWith("/vouchers");
  });

  it("each refusal has its own text", async () => {
    const texts = new Set<string>();
    for (const err of [
      refusal(Code.FailedPrecondition, "VOUCHER_SAVE_LIMIT"),
      refusal(Code.FailedPrecondition, "VOUCHER_INACTIVE"),
      refusal(Code.Unauthenticated),
      refusal(Code.Unavailable),
    ]) {
      vi.mocked(saveVoucher).mockRejectedValueOnce(err);
      const res = await actions.saveVoucherAction("v1");
      expect(res.ok).toBe(false);
      if (res.ok) return;
      expect(res.error).not.toContain("raw server text");
      texts.add(res.error);
    }
    expect(texts.size).toBe(4);
    expect([...texts][0]).toContain("Bạn đã lưu");
    vi.mocked(saveVoucher).mockRejectedValueOnce(refusal(Code.NotFound));
    const gone = await actions.saveVoucherAction("v1");
    expect(gone.ok ? "" : gone.error).toContain("không lưu được");
  });

  it("a failed removal says so", async () => {
    vi.mocked(unsaveVoucher).mockRejectedValueOnce(refusal(Code.Unavailable));
    const res = await actions.unsaveVoucherAction("v1");
    expect(res).toMatchObject({ ok: false });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});
