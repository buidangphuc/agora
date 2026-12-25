import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  type ViewPaymentAttempt,
  completeMockPayment,
  getPaymentAttempt,
  startPayment,
} from "@/lib/gateway/payment";
import { ErrorInfo } from "@fe-platform/contract/errors";
import {
  MockPaymentOutcome,
  PaymentAttemptStatus,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import {
  completeMockPaymentAction,
  readAttemptAction,
  startPaymentAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/payment", () => ({
  startPayment: vi.fn(),
  getPaymentAttempt: vi.fn(),
  completeMockPayment: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";
const attempt = (extra: Partial<ViewPaymentAttempt> = {}) =>
  ({
    id: "a1",
    status: PaymentAttemptStatus.STARTED,
    confirming: false,
    items: [{ orderId: "o1", amount: 1, status: PaymentStatus.PENDING }],
    ...extra,
  }) as ViewPaymentAttempt;

beforeEach(() => vi.clearAllMocks());

describe("startPaymentAction", () => {
  it("sends the buyer to the page of the provider", async () => {
    vi.mocked(startPayment).mockResolvedValue({
      attempt: attempt(),
      redirectUrl: "https://pay.example/a1",
    });
    await expect(startPaymentAction(["o1", "o2"])).resolves.toEqual({
      ok: true,
      next: "https://pay.example/a1",
    });
    expect(startPayment).toHaveBeenCalledWith(["o1", "o2"]);
  });

  it("does not follow an unsafe address", async () => {
    vi.mocked(startPayment).mockResolvedValue({
      attempt: attempt(),
      redirectUrl: "//evil.example",
    });
    await expect(startPaymentAction(["o1"])).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });

  it("goes to the result while the money is being confirmed", async () => {
    vi.mocked(startPayment).mockResolvedValue({
      attempt: attempt({ confirming: true }),
      redirectUrl: "",
    });
    await expect(startPaymentAction(["o1"])).resolves.toEqual({
      ok: true,
      next: "/checkout/pay/return?attempt=a1",
    });
  });

  it("reports an order that needs no payment as paid", async () => {
    vi.mocked(startPayment).mockResolvedValue({
      attempt: null,
      redirectUrl: "",
    });
    await expect(startPaymentAction(["o1"])).resolves.toEqual({
      ok: true,
      paid: true,
    });
  });

  it("names a refused method and hides every other cause", async () => {
    vi.mocked(startPayment).mockRejectedValueOnce(
      new ConnectError("raw", Code.FailedPrecondition, undefined, [
        new ErrorInfo({ reason: "PAYMENT_METHOD_DISABLED", domain: "payment" }),
      ]),
    );
    await expect(startPaymentAction(["o1"])).resolves.toEqual({
      ok: false,
      refused: true,
      error: "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
    });
    vi.mocked(startPayment).mockRejectedValueOnce(new Error("raw"));
    await expect(startPaymentAction(["o1"])).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("completeMockPaymentAction", () => {
  it.each([
    [true, MockPaymentOutcome.SUCCESS],
    [false, MockPaymentOutcome.FAILURE],
  ])("success=%s goes to the result page", async (success, outcome) => {
    vi.mocked(completeMockPayment).mockResolvedValue();
    await expect(completeMockPaymentAction("a1", success)).resolves.toEqual({
      ok: true,
      next: "/checkout/pay/return?attempt=a1",
    });
    expect(completeMockPayment).toHaveBeenCalledWith("a1", outcome);
  });

  it("reports a failed call", async () => {
    vi.mocked(completeMockPayment).mockRejectedValue(new Error("raw"));
    await expect(completeMockPaymentAction("a1", true)).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("readAttemptAction", () => {
  it("reads the outcome from the server and keeps waiting on a failure", async () => {
    vi.mocked(getPaymentAttempt).mockResolvedValueOnce(
      attempt({ status: PaymentAttemptStatus.FAILED }),
    );
    await expect(readAttemptAction("a1")).resolves.toBe("failed");
    vi.mocked(getPaymentAttempt).mockResolvedValueOnce(null);
    await expect(readAttemptAction("a1")).resolves.toBe("waiting");
    vi.mocked(getPaymentAttempt).mockRejectedValueOnce(new Error("down"));
    await expect(readAttemptAction("a1")).resolves.toBe("waiting");
  });
});
