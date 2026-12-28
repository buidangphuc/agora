import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { PayoutRow } from "@/lib/gateway/payouts";
import { PayoutRowControls } from "./PayoutRowControls";
import { completePayoutAction } from "./payoutActions";

vi.mock("./payoutActions", () => ({
  completePayoutAction: vi.fn(),
  rejectPayoutAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const row = (over: Partial<PayoutRow>): PayoutRow => ({
  id: "p1",
  sellerId: "s1",
  amount: 100000,
  bankCode: "VCB",
  accountNumber: "0123456789",
  accountName: "NGUYEN VAN A",
  createdAt: "2026-01-01T00:00:00.000Z",
  sellerBalance: 400000,
  canComplete: true,
  xuIncome: 0,
  xuSharePercent: 0,
  needsReview: false,
  sellerBanned: false,
  ...over,
});

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(completePayoutAction).mockResolvedValue({
    ok: true,
    message: "ok",
  });
});
afterEach(cleanup);

const open = () =>
  fireEvent.click(screen.getByRole("button", { name: "Hoàn tất" }));

describe("PayoutRowControls", () => {
  it("sends the release only for a banned seller", async () => {
    render(<PayoutRowControls payout={row({})} />);
    open();
    expect(screen.queryByText(/đã bị khoá/)).toBeNull();
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận đã chuyển tiền" }),
    );
    await waitFor(() => expect(completePayoutAction).toHaveBeenCalledTimes(1));
    expect(vi.mocked(completePayoutAction).mock.calls[0]).toEqual(["p1"]);
    cleanup();

    render(
      <PayoutRowControls payout={row({ id: "p2", sellerBanned: true })} />,
    );
    open();
    screen.getByText(/Tài khoản người bán đã bị khoá/);
    expect(
      screen.queryByRole("button", { name: "Xác nhận đã chuyển tiền" }),
    ).toBeNull();
    fireEvent.click(
      screen.getByRole("button", { name: "Giải ngân cho người bị khoá" }),
    );
    await waitFor(() => expect(completePayoutAction).toHaveBeenCalledTimes(2));
    expect(vi.mocked(completePayoutAction).mock.calls[1]).toEqual(["p2", true]);
  });
});
