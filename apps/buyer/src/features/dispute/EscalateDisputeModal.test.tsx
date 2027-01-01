import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ViewDispute } from "@/lib/gateway/disputes";
import { setupUser } from "@/test/user";

import { EscalateDisputeModal } from "./EscalateDisputeModal";
import { createDisputeAction } from "./actions";

vi.mock("./actions", () => ({
  createDisputeAction: vi.fn(),
  resolveDisputeAction: vi.fn(),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

// Contract under test (implementer creates EscalateDisputeModal.tsx):
//   <EscalateDisputeModal isOpen onClose orderId returnId />
//   textarea data-testid="dispute-reason", submit button data-testid="dispute-submit"
//   (label "Gửi khiếu nại"); validation / refusal text rendered as plain text.
// On success: onClose(); on refusal: message shown, reason kept.

const created: ViewDispute = {
  id: "d1",
  orderId: "o1",
  claimantId: "b1",
  defendantId: "seller-1",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  awardedValue: 0,
  awardLimit: 0,
  awardFixed: false,
  createdAt: "2026-10-22T00:00:00.000Z",
};

function setup() {
  const onClose = vi.fn();
  render(
    <EscalateDisputeModal
      isOpen
      onClose={onClose}
      orderId="o1"
      returnId="r1"
    />,
  );
  return { onClose };
}

function typeReason(value: string) {
  fireEvent.change(screen.getByTestId("dispute-reason"), {
    target: { value },
  });
}

beforeEach(() => vi.clearAllMocks());

describe("EscalateDisputeModal", () => {
  it("[Escalation creates a dispute] sends the trimmed reason once and closes", async () => {
    vi.mocked(createDisputeAction).mockResolvedValue({
      ok: true,
      data: created,
    });
    const { onClose } = setup();
    typeReason("  Người bán từ chối vô lý  ");
    await setupUser().click(screen.getByTestId("dispute-submit"));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(createDisputeAction).toHaveBeenCalledTimes(1);
    expect(createDisputeAction).toHaveBeenCalledWith({
      orderId: "o1",
      returnId: "r1",
      reason: "Người bán từ chối vô lý",
    });
  });

  it.each(["", "   ", "\n\t "])(
    "[Blank reason is refused locally] refuses a blank reason without a call (%j)",
    async (value) => {
      setup();
      typeReason(value);
      await setupUser().click(screen.getByTestId("dispute-submit"));
      expect(
        screen.getByText("Vui lòng nhập lý do khiếu nại."),
      ).toBeInTheDocument();
      expect(createDisputeAction).not.toHaveBeenCalled();
      expect(await violations(document.body)).toEqual([]);
    },
  );

  it("[Reason at the length limit] accepts 1000 characters and refuses 1001", async () => {
    vi.mocked(createDisputeAction).mockResolvedValue({
      ok: true,
      data: created,
    });
    const user = setupUser();
    const first = setup();
    typeReason("a".repeat(1001));
    await user.click(screen.getByTestId("dispute-submit"));
    expect(screen.getByText("Lý do tối đa 1000 ký tự.")).toBeInTheDocument();
    expect(createDisputeAction).not.toHaveBeenCalled();
    expect(first.onClose).not.toHaveBeenCalled();

    typeReason("a".repeat(1000));
    await user.click(screen.getByTestId("dispute-submit"));
    await waitFor(() => expect(createDisputeAction).toHaveBeenCalledTimes(1));
    expect(vi.mocked(createDisputeAction).mock.calls[0][0].reason).toBe(
      "a".repeat(1000),
    );
  });

  it.each([
    "Khoản này không còn khiếu nại được. Hãy tải lại trang để xem trạng thái mới.",
    "Khoản này đã có khiếu nại đang xử lý.",
    "Bạn không có quyền khiếu nại đơn hàng này.",
    "Không gửi được khiếu nại. Vui lòng thử lại sau.",
  ])(
    "[Server says the return cannot be escalated / A dispute already exists / Buyer is not a party / Gateway outage on create] shows a refusal message, keeps the reason and adds no entry: %s",
    async (message) => {
      vi.mocked(createDisputeAction).mockResolvedValue({
        ok: false,
        error: message,
      });
      const { onClose } = setup();
      expect(await violations(document.body)).toEqual([]);
      typeReason("Người bán từ chối vô lý");
      await setupUser().click(screen.getByTestId("dispute-submit"));

      expect(await screen.findByText(message)).toBeInTheDocument();
      expect(await violations(document.body)).toEqual([]);
      expect(screen.getByTestId("dispute-reason")).toHaveValue(
        "Người bán từ chối vô lý",
      );
      expect(onClose).not.toHaveBeenCalled();
      expect(screen.getByTestId("dispute-submit")).toBeEnabled();
    },
  );

  it("[Double click sends one request] is single-flight", async () => {
    let resolve: (v: Awaited<ReturnType<typeof createDisputeAction>>) => void =
      () => {};
    vi.mocked(createDisputeAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const { onClose } = setup();
    typeReason("Người bán từ chối vô lý");
    const submit = screen.getByTestId("dispute-submit");
    fireEvent.click(submit);
    fireEvent.click(submit);

    await waitFor(() =>
      expect(screen.getByTestId("dispute-submit")).toBeDisabled(),
    );
    expect(createDisputeAction).toHaveBeenCalledTimes(1);

    resolve({ ok: true, data: created });
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(createDisputeAction).toHaveBeenCalledTimes(1);
  });
});
