import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/lib/gateway/promotion", () => ({
  previewVoucher: vi.fn(),
}));

import { previewVoucher } from "@/lib/gateway/promotion";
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
