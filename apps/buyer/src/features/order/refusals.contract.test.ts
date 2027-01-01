import { readFileSync } from "node:fs";
import { join } from "node:path";

import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { addBundleToCartAction } from "@/features/cart/actions";
import { createReviewAction } from "@/features/review/actions";
import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { addBundleToCart } from "@/lib/gateway/cart";
import { createOrder } from "@/lib/gateway/orders";
import { createReview } from "@/lib/gateway/reviews";
import { ErrorInfo } from "@fe-platform/contract/errors";

import { checkoutAction } from "./actions";
import { buyerOrderError, buyerPaymentRefusal } from "./refusals";

vi.mock("@/lib/gateway/cart", () => ({
  addBundleToCart: vi.fn(),
  reorder: vi.fn(),
}));
vi.mock("@/lib/gateway/orders", () => ({ createOrder: vi.fn() }));
vi.mock("@/lib/gateway/reviews", () => ({ createReview: vi.fn() }));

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
const shown = table.filter((row) => row.audience.includes("buyer"));
const rows = shown.filter((row) => row.domain === "order");

const refused = (row: RefusalRow) =>
  new ConnectError("raw server text", Code[row.code], undefined, [
    new ErrorInfo({ reason: row.reason, domain: row.domain }),
  ]);

async function checkoutText(err: ConnectError) {
  vi.mocked(createOrder).mockRejectedValue(err);
  const res = await checkoutAction({ addressId: "a1" });
  return res.ok ? "" : res.error;
}

async function bundleText(err: ConnectError) {
  vi.mocked(addBundleToCart).mockRejectedValue(err);
  const res = await addBundleToCartAction("b1");
  return res.ok ? "" : res.error;
}

const handledByCode: Record<string, (err: ConnectError) => Promise<string>> = {
  ADDRESS_UNAVAILABLE: checkoutText,
  PROMOTION_UNAVAILABLE: checkoutText,
  CHECKOUT_IN_PROGRESS: checkoutText,
  BUNDLE_NOT_FOUND: bundleText,
  BUNDLE_UNAVAILABLE: bundleText,
};

beforeEach(() => vi.clearAllMocks());

describe("refusal reasons the services send to a buyer", () => {
  it("come from order, payment and engagement, and the other domains in their own tests", () => {
    expect(new Set(shown.map((row) => row.domain))).toEqual(
      new Set([
        "engagement",
        "order",
        "payment",
        "identity",
        "referral",
        "promotion.platform",
      ]),
    );
  });

  it.each(rows)("$reason has its own text", async (row) => {
    const show = handledByCode[row.reason] ?? buyerOrderError;
    const text = await show(refused(row));
    expect(text).not.toBe("");
    expect(text).not.toBe(GENERIC_ERROR_MESSAGE);
    expect(text).not.toContain("raw server text");
  });

  it.each(shown.filter((row) => row.domain === "payment"))(
    "$reason of payment has its own text",
    (row) => {
      const text = buyerPaymentRefusal(refused(row));
      expect(text).toBeTruthy();
      expect(text).not.toContain("raw server text");
      expect(
        buyerPaymentRefusal(refused({ ...row, domain: "order" })),
      ).toBeUndefined();
    },
  );

  it("every payment refusal has its text", () => {
    const texts = shown
      .filter((row) => row.domain === "payment")
      .map((row) => [row.reason, buyerPaymentRefusal(refused(row))]);
    expect(Object.fromEntries(texts)).toEqual({
      CHECKOUT_MIXED: "Các đơn này không thể thanh toán cùng nhau.",
      ORDER_NOT_AWAITING_PAYMENT: "Đơn này không còn chờ thanh toán.",
      PAYMENT_DEADLINE_PASSED: "Đơn đã hết hạn thanh toán.",
      PAYMENT_METHOD_DISABLED:
        "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
    });
  });

  it.each(shown.filter((row) => row.domain === "engagement"))(
    "$reason of engagement has its own text",
    async (row) => {
      const text = async (reason: string) => {
        vi.mocked(createReview).mockRejectedValue(refused({ ...row, reason }));
        const res = await createReviewAction("l1", 5, "Tốt", "o1");
        return res.ok ? "" : res.error;
      };
      expect(await text(row.reason)).not.toBe(await text("SOMETHING_NEW"));
      expect(await text(row.reason)).not.toContain("raw server text");
    },
  );

  it("handled by code are all still sent", () => {
    const sent = rows.map((row) => row.reason);
    expect(sent).toEqual(expect.arrayContaining(Object.keys(handledByCode)));
  });
});
