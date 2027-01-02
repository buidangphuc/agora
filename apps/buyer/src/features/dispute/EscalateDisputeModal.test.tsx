import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { redirect } from "next/navigation";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import type { ViewDispute } from "@/lib/gateway/disputes";
import { pickPng } from "@/test/pickFile";
import { setupUser } from "@/test/user";

import { uploadPicture } from "@/lib/upload/pictures";
import { EscalateDisputeModal } from "./EscalateDisputeModal";
import { createDisputeAction } from "./actions";

vi.mock("@/lib/upload/pictures", async (original) => ({
  ...(await original<typeof import("@/lib/upload/pictures")>()),
  uploadPicture: vi.fn(),
}));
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
//   select "Lý do khiếu nại", textarea "Mô tả", button data-testid="dispute-submit"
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

const noteBox = () => screen.getByLabelText(/^Mô tả/);

function choose(code: string) {
  fireEvent.change(screen.getByLabelText(/^Lý do khiếu nại/), {
    target: { value: code },
  });
}

function typeReason(value: string, code = "OTHER") {
  choose(code);
  fireEvent.change(noteBox(), { target: { value } });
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
      reasonCode: "OTHER",
      reason: "Người bán từ chối vô lý",
      evidenceKeys: [],
    });
  });

  it.each(["", "   ", "\n\t "])(
    "[Blank reason is refused locally] refuses a blank reason without a call (%j)",
    async (value) => {
      setup();
      typeReason(value);
      await setupUser().click(screen.getByTestId("dispute-submit"));
      expect(
        screen.getByText("Nhập mô tả khi chọn lý do khác."),
      ).toBeInTheDocument();
      expect(createDisputeAction).not.toHaveBeenCalled();
      expect(await violations(document.body)).toEqual([]);
    },
  );

  it("[Reason at the length limit] accepts 1000 characters and holds no more", async () => {
    vi.mocked(createDisputeAction).mockResolvedValue({
      ok: true,
      data: created,
    });
    setup();
    typeReason("a".repeat(1001));
    expect(noteBox()).toHaveValue("a".repeat(1000));
    await setupUser().click(screen.getByTestId("dispute-submit"));
    await waitFor(() => expect(createDisputeAction).toHaveBeenCalledTimes(1));
    expect(vi.mocked(createDisputeAction).mock.calls[0][0].reason).toBe(
      "a".repeat(1000),
    );
  });

  it("offers the eight reasons and asks for one", async () => {
    setup();
    expect(
      [...screen.getByLabelText(/^Lý do khiếu nại/).querySelectorAll("option")]
        .map((o) => o.textContent)
        .slice(1),
    ).toEqual([
      "Chưa nhận được hàng",
      "Không đúng mô tả",
      "Hàng hư hỏng",
      "Giao sai hàng",
      "Thiếu hàng",
      "Nghi là hàng giả",
      "Người bán từ chối hoặc chưa hoàn tiền",
      "Khác",
    ]);
    await setupUser().click(screen.getByTestId("dispute-submit"));
    expect(screen.getByText("Vui lòng chọn lý do.")).toBeInTheDocument();
    expect(createDisputeAction).not.toHaveBeenCalled();
  });

  it("sends a code without a note and the keys of the evidence", async () => {
    vi.mocked(uploadPicture).mockResolvedValue("dispute/k1");
    vi.mocked(createDisputeAction).mockResolvedValue({
      ok: true,
      data: created,
    });
    setup();
    const user = setupUser();
    pickPng(screen.getByLabelText("Ảnh bằng chứng (tùy chọn)"));
    await screen.findByRole("button", { name: "Xóa a.png" });
    choose("DAMAGED");
    await user.click(screen.getByTestId("dispute-submit"));
    expect(uploadPicture).toHaveBeenCalledWith(
      "DISPUTE_EVIDENCE",
      expect.any(File),
      expect.any(Function),
    );
    expect(createDisputeAction).toHaveBeenCalledWith({
      orderId: "o1",
      returnId: "r1",
      reasonCode: "DAMAGED",
      reason: "",
      evidenceKeys: ["dispute/k1"],
    });
  });

  it("does not send while a picture has failed to upload", async () => {
    const user = setupUser();
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(uploadPicture).mockRejectedValue(new Error("store"));
    vi.mocked(createDisputeAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    pickPng(screen.getByLabelText("Ảnh bằng chứng (tùy chọn)"));
    await screen.findByRole("button", { name: "Thử lại a.png" });
    choose("DAMAGED");
    await user.click(screen.getByTestId("dispute-submit"));
    expect(
      screen.getByText(
        "Có ảnh chưa tải lên được. Hãy thử lại hoặc xóa ảnh đó.",
      ),
    ).toBeInTheDocument();
    expect(createDisputeAction).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Xóa a.png" }));
    await user.click(screen.getByTestId("dispute-submit"));
    expect(createDisputeAction).toHaveBeenCalledTimes(1);
  });

  it("does not send while evidence is still uploading", async () => {
    vi.mocked(uploadPicture).mockReturnValue(new Promise(() => {}));
    setup();
    const user = setupUser();
    pickPng(screen.getByLabelText("Ảnh bằng chứng (tùy chọn)"));
    choose("DAMAGED");
    await user.click(screen.getByTestId("dispute-submit"));
    expect(screen.getByText("Đang tải tệp lên.")).toBeInTheDocument();
    expect(createDisputeAction).not.toHaveBeenCalled();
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
      expect(noteBox()).toHaveValue("Người bán từ chối vô lý");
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

  it("says in place that no answer came when the action throws", async () => {
    vi.mocked(createDisputeAction).mockRejectedValue(new Error("offline"));
    const { onClose } = setup();
    choose("DAMAGED");
    await setupUser().click(screen.getByTestId("dispute-submit"));
    expect(await screen.findByText(GENERIC_ERROR_MESSAGE)).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("lets a redirect of the action pass without a message", async () => {
    let thrown: unknown;
    try {
      redirect("/login");
    } catch (error) {
      thrown = error;
    }
    vi.mocked(createDisputeAction).mockRejectedValue(thrown);
    const { onClose } = setup();
    choose("DAMAGED");
    await setupUser().click(screen.getByTestId("dispute-submit"));
    await waitFor(() =>
      expect(screen.getByTestId("dispute-submit")).toBeEnabled(),
    );
    expect(screen.queryByText(GENERIC_ERROR_MESSAGE)).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
  });
});
