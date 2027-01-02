import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { uploadPicture } from "@/lib/upload/pictures";
import { pickPng } from "@/test/pickFile";
import { setupUser } from "@/test/user";
import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";
import { ReviewModal } from "./ReviewModal";
import { createReviewAction } from "./actions";

vi.mock("@/lib/upload/pictures", async (original) => ({
  ...(await original<typeof import("@/lib/upload/pictures")>()),
  uploadPicture: vi.fn(),
}));

vi.mock("./actions", () => ({
  createReviewAction: vi.fn(),
  markReviewHelpfulAction: vi.fn(),
}));

function renderModal(
  props: Partial<React.ComponentProps<typeof ReviewModal>> = {},
) {
  const onClose = vi.fn();
  const onSuccess = vi.fn();
  render(
    <ToastProvider>
      <ReviewModal
        listingId="l1"
        orderId="o1"
        productTitle="Áo thun"
        onClose={onClose}
        onSuccess={onSuccess}
        {...props}
      />
    </ToastProvider>,
  );
  return { onClose, onSuccess };
}

beforeEach(() => vi.clearAllMocks());

describe("ReviewModal", () => {
  it("says before sending that a review cannot be changed", () => {
    renderModal();
    expect(
      screen.getByText("Sau khi gửi, bạn không thể sửa đánh giá."),
    ).toBeInTheDocument();
    expect(createReviewAction).not.toHaveBeenCalled();
  });

  it("goes pending -> success: loading submit, disabled controls, then toast, onSuccess and close", async () => {
    const user = setupUser();
    let resolve: (v: { ok: true }) => void = () => {};
    vi.mocked(createReviewAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const { onClose, onSuccess } = renderModal();

    await user.click(screen.getByRole("radio", { name: "4 sao" }));
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "  Tốt lắm  ");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));

    expect(createReviewAction).toHaveBeenCalledWith(
      "l1",
      4,
      "Tốt lắm",
      "o1",
      [],
    );
    const submit = screen.getByRole("button", { name: "Hoàn thành" });
    expect(submit).toHaveAttribute("aria-busy", "true");
    expect(screen.getByLabelText("Nhận xét chi tiết")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Hủy" })).toBeDisabled();
    expect(onClose).not.toHaveBeenCalled();

    await act(async () => {
      resolve({ ok: true });
    });

    expect(
      await screen.findByText("Đánh giá sản phẩm thành công!"),
    ).toBeInTheDocument();
    expect(onSuccess).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("keeps the modal open with an inline Alert when the action fails", async () => {
    const user = setupUser();
    vi.mocked(createReviewAction).mockResolvedValue({
      ok: false,
      error: "Bạn đã đánh giá sản phẩm này",
    });
    const { onClose } = renderModal();
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Bạn đã đánh giá sản phẩm này",
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Hoàn thành" })).toBeEnabled();
    expect(screen.getByLabelText("Nhận xét chi tiết")).toBeEnabled();
  });

  it("blocks an empty comment without calling the action", async () => {
    const user = setupUser();
    renderModal();
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(createReviewAction).not.toHaveBeenCalled();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Vui lòng nhập nội dung đánh giá.",
    );
  });

  it("shows a generic Alert when the action throws", async () => {
    const user = setupUser();
    vi.mocked(createReviewAction).mockRejectedValue(new Error("boom"));
    renderModal();
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.",
    );
  });

  it("keeps the modal open and the comment on error", async () => {
    const user = setupUser();
    vi.mocked(createReviewAction).mockResolvedValue({
      ok: false,
      error: "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau.",
    });
    const { onClose, onSuccess } = renderModal();
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "Giữ lại nhé");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau.",
    );
    expect(screen.getByLabelText("Nhận xét chi tiết")).toHaveValue(
      "Giữ lại nhé",
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it("shows the ineligible-order message", async () => {
    const user = setupUser();
    const msg =
      "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn.";
    vi.mocked(createReviewAction).mockResolvedValue({ ok: false, error: msg });
    const { onClose } = renderModal();
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(msg);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("always sends the order id it was given", async () => {
    const user = setupUser();
    vi.mocked(createReviewAction).mockResolvedValue({ ok: true });
    renderModal({ orderId: "o-77" });
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(vi.mocked(createReviewAction).mock.calls[0][3]).toBe("o-77");
  });

  it("sends the keys of the uploaded pictures", async () => {
    const user = setupUser();
    vi.mocked(uploadPicture).mockResolvedValue("review/k1");
    vi.mocked(createReviewAction).mockResolvedValue({ ok: true });
    renderModal();
    pickPng(screen.getByLabelText("Ảnh đánh giá (tùy chọn)"));
    await screen.findByRole("button", { name: "Xóa a.png" });
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(uploadPicture).toHaveBeenCalledWith(
      "REVIEW",
      expect.any(File),
      expect.any(Function),
    );
    expect(vi.mocked(createReviewAction).mock.calls[0][4]).toEqual([
      "review/k1",
    ]);
  });

  it("does not send while a picture has failed to upload", async () => {
    const user = setupUser();
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(uploadPicture).mockRejectedValue(new Error("store"));
    vi.mocked(createReviewAction).mockResolvedValue({ ok: false, error: "x" });
    renderModal();
    pickPng(screen.getByLabelText("Ảnh đánh giá (tùy chọn)"));
    await screen.findByRole("button", { name: "Thử lại a.png" });
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(
      screen.getByText(
        "Có ảnh chưa tải lên được. Hãy thử lại hoặc xóa ảnh đó.",
      ),
    ).toBeInTheDocument();
    expect(createReviewAction).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Xóa a.png" }));
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(createReviewAction).toHaveBeenCalledTimes(1);
  });

  it("does not send while a picture is still uploading", async () => {
    const user = setupUser();
    vi.mocked(uploadPicture).mockReturnValue(new Promise(() => {}));
    renderModal();
    pickPng(screen.getByLabelText("Ảnh đánh giá (tùy chọn)"));
    await user.type(screen.getByLabelText("Nhận xét chi tiết"), "ok");
    await user.click(screen.getByRole("button", { name: "Hoàn thành" }));
    expect(await screen.findByText("Đang tải tệp lên.")).toBeInTheDocument();
    expect(createReviewAction).not.toHaveBeenCalled();
  });

  it("holds a comment of at most 2000 characters", () => {
    renderModal();
    const box = screen.getByLabelText("Nhận xét chi tiết");
    fireEvent.change(box, { target: { value: "a".repeat(2001) } });
    expect(box).toHaveValue("a".repeat(2000));
  });
});
