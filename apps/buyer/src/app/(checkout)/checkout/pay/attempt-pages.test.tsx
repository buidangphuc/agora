import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  type ViewPaymentAttempt,
  getPaymentAttempt,
} from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import {
  PaymentAttemptStatus,
  PaymentMethod,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import MockProviderLayout from "./mock/[attemptId]/layout";
import MockProviderPage from "./mock/[attemptId]/page";
import PaymentReturnPage from "./return/page";

class Signal extends Error {}
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
  redirect: (url: string) => {
    throw new Signal(`redirect:${url}`);
  },
  notFound: () => {
    throw new Signal("notFound");
  },
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/payment", () => ({ getPaymentAttempt: vi.fn() }));
vi.mock("@/features/payment/actions", () => ({
  completeMockPaymentAction: vi.fn(),
  readAttemptAction: vi.fn(),
}));

const attempt = (extra: Partial<ViewPaymentAttempt> = {}) => ({
  id: "a1",
  status: PaymentAttemptStatus.STARTED,
  method: PaymentMethod.MOCK_MOMO,
  amount: 420000,
  confirming: false,
  items: [
    { orderId: "o1", amount: 300000, status: PaymentStatus.PENDING },
    { orderId: "o2", amount: 120000, status: PaymentStatus.PENDING },
  ],
  ...extra,
});

async function open(page: () => Promise<React.ReactNode>) {
  try {
    render(await page());
    return null;
  } catch (e) {
    if (e instanceof Signal) return e.message;
    throw e;
  }
}
const mockPage = () =>
  MockProviderPage({ params: Promise.resolve({ attemptId: "a1" }) });
const returnPage = (query: { attempt?: string | string[] }) => () =>
  PaymentReturnPage({ searchParams: Promise.resolve(query) });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u1", name: "U", scopes: [] });
  vi.mocked(getPaymentAttempt).mockResolvedValue(attempt());
});

describe("/checkout/pay/mock/[attemptId]", () => {
  it("shows the whole amount and the two outcomes", async () => {
    expect(await open(mockPage)).toBeNull();
    expect(screen.getByText("420.000đ")).toBeInTheDocument();
    expect(screen.getByText("Ví điện tử (Demo)")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Thanh toán thành công" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Thanh toán thất bại" }),
    ).toBeEnabled();
  });

  it.each([
    ["settled", { status: PaymentAttemptStatus.SETTLED }],
    ["failed", { status: PaymentAttemptStatus.FAILED }],
    ["being confirmed", { confirming: true }],
  ])("an attempt that is %s goes to its result", async (_n, extra) => {
    vi.mocked(getPaymentAttempt).mockResolvedValue(attempt(extra));
    expect(await open(mockPage)).toBe(
      "redirect:/checkout/pay/return?attempt=a1",
    );
  });

  it("is hidden from guests and from other buyers", async () => {
    const layout = () =>
      MockProviderLayout({
        children: null,
        params: Promise.resolve({ attemptId: "a1" }),
      });
    vi.mocked(getPaymentAttempt).mockResolvedValue(null);
    expect(await open(layout)).toBe("notFound");
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getPaymentAttempt).mockClear();
    expect(await open(layout)).toBe(
      "redirect:/login?returnUrl=%2Fcheckout%2Fpay%2Fmock%2Fa1",
    );
    expect(getPaymentAttempt).not.toHaveBeenCalled();
  });
});

describe("/checkout/pay/return", () => {
  it("believes the server and not the address", async () => {
    expect(
      await open(
        returnPage({ attempt: "a1", outcome: "paid" } as { attempt: string }),
      ),
    ).toBeNull();
    expect(
      screen.getByRole("heading", { name: "Đang chờ kết quả thanh toán" }),
    ).toBeInTheDocument();
    expect(getPaymentAttempt).toHaveBeenCalledWith("a1");
  });

  it("shows a payment that is settled", async () => {
    vi.mocked(getPaymentAttempt).mockResolvedValue(
      attempt({
        status: PaymentAttemptStatus.SETTLED,
        items: [{ orderId: "o1", amount: 1, status: PaymentStatus.PAID }],
      }),
    );
    expect(await open(returnPage({ attempt: "a1" }))).toBeNull();
    expect(
      screen.getByRole("heading", { name: "Thanh toán thành công" }),
    ).toBeInTheDocument();
  });

  it.each([{}, { attempt: "" }, { attempt: ["a1", "a2"] }])(
    "an address without one attempt is not found (%o)",
    async (query) => {
      expect(await open(returnPage(query))).toBe("notFound");
      expect(getPaymentAttempt).not.toHaveBeenCalled();
    },
  );

  it("hides an attempt of another buyer and sends a guest to login", async () => {
    vi.mocked(getPaymentAttempt).mockResolvedValue(null);
    expect(await open(returnPage({ attempt: "a1" }))).toBe("notFound");
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect(await open(returnPage({ attempt: "a1" }))).toBe(
      "redirect:/login?returnUrl=%2Fcheckout%2Fpay%2Freturn%3Fattempt%3Da1",
    );
  });
});
