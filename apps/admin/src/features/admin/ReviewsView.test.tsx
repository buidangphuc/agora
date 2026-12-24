import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ReviewRow } from "@/lib/gateway/reviews";

import { ReviewsView } from "./ReviewsView";
import { hideReviewAction } from "./reviewActions";

vi.mock("./reviewActions", () => ({ hideReviewAction: vi.fn() }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const row = (over: Partial<ReviewRow> = {}): ReviewRow => ({
  id: "r1",
  author: "Lan",
  rating: 2,
  comment: "Hàng kém",
  photos: [],
  verified: true,
  createdAt: "2026-12-01T17:30:00.000Z",
  ...over,
});

const show = (rows: ReviewRow[], extra = {}) =>
  render(
    <ReviewsView
      listing="l-1"
      rating={0}
      page={1}
      total={rows.length}
      rows={rows}
      {...extra}
    />,
  );

const hideButton = () => screen.getByRole("button", { name: "Ẩn" });
const dialog = () => screen.getByRole("dialog", { name: "Ẩn đánh giá" });
const reason = () => within(dialog()).getByLabelText("Lý do ẩn");
const confirm = () =>
  within(dialog()).getByRole("button", { name: "Ẩn đánh giá" });

function openWith(text: string) {
  show([row()]);
  fireEvent.click(hideButton());
  fireEvent.change(reason(), { target: { value: text } });
}

describe("ReviewsView list", () => {
  it("shows each review with its stars, purchase and time in Vietnam", () => {
    show([
      row(),
      row({ id: "r2", author: "Minh", rating: 5, verified: false }),
    ]);
    const [, first, second] = screen.getAllByRole("row");
    for (const text of [
      "Lan",
      "2 sao",
      "Hàng kém",
      "Đã mua hàng",
      "2026-12-02 00:30",
    ]) {
      expect(within(first).getByText(text)).toBeInTheDocument();
    }
    expect(within(second).getByText("5 sao")).toBeInTheDocument();
    expect(within(second).getByText("Chưa xác minh")).toBeInTheDocument();
  });

  it("renders markup in a comment as text", () => {
    const { container } = show([row({ comment: "<img src=x onerror=a()>" })]);
    expect(screen.getByText("<img src=x onerror=a()>")).toBeInTheDocument();
    expect(container.querySelector("img")).toBeNull();
  });

  it("links the photos without a referrer", () => {
    show([row({ photos: ["https://media.test/a.png"] })]);
    const link = screen.getByRole("link", { name: "Ảnh 1" });
    expect(link).toHaveAttribute("href", "https://media.test/a.png");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("keeps the listing and the filter in the search form", () => {
    show([row()], { rating: 2 });
    expect(screen.getByLabelText("Mã tin đăng")).toHaveValue("l-1");
    expect(screen.getByLabelText("Số sao")).toHaveValue("2");
  });

  it("links the other pages with the listing and the filter", () => {
    show([row()], { rating: 2, page: 2, total: 45 });
    expect(screen.getByRole("link", { name: "Trang 3" })).toHaveAttribute(
      "href",
      "/admin/reviews?listing=l-1&rating=2&page=3",
    );
    expect(screen.getByRole("link", { name: "Trang 2" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.queryByRole("link", { name: "Trang 4" })).toBeNull();
  });
});

describe("ReviewsView hide dialog", () => {
  it("says that hiding cannot be undone", () => {
    show([row()]);
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(hideButton());
    expect(dialog()).toHaveTextContent("Không thể hoàn tác");
  });

  it("does not hide without a reason", () => {
    openWith("   ");
    fireEvent.click(confirm());
    expect(dialog()).toHaveTextContent("Vui lòng nhập lý do ẩn.");
    expect(reason()).toHaveAttribute("aria-invalid", "true");
    expect(hideReviewAction).not.toHaveBeenCalled();
  });

  it("sends 500 characters and refuses 501", async () => {
    vi.mocked(hideReviewAction).mockResolvedValue({ ok: true, message: "ok" });
    openWith("a".repeat(501));
    fireEvent.click(confirm());
    expect(dialog()).toHaveTextContent("Lý do ẩn tối đa 500 ký tự.");
    expect(hideReviewAction).not.toHaveBeenCalled();
    fireEvent.change(reason(), { target: { value: "a".repeat(500) } });
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(hideReviewAction).toHaveBeenCalledWith("r1", "a".repeat(500)),
    );
  });

  it("closes with a toast after a hide", async () => {
    vi.mocked(hideReviewAction).mockResolvedValue({
      ok: true,
      message: "Đã ẩn đánh giá.",
    });
    openWith("Spam quảng cáo");
    fireEvent.click(confirm());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(hideReviewAction).toHaveBeenCalledWith("r1", "Spam quảng cáo");
    expect(toast.success).toHaveBeenCalledWith("Đã ẩn đánh giá.");
  });

  it("sends one request while pending", async () => {
    let finish: (v: { ok: true; message: string }) => void = () => {};
    vi.mocked(hideReviewAction).mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    openWith("Spam");
    fireEvent.click(confirm());
    fireEvent.click(confirm());
    await waitFor(() => expect(confirm()).toBeDisabled());
    const cancel = within(dialog()).getByRole("button", { name: "Huỷ" });
    expect(cancel).toBeDisabled();
    fireEvent.keyDown(dialog(), { key: "Escape" });
    expect(dialog()).toBeInTheDocument();
    finish({ ok: true, message: "ok" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(hideReviewAction).toHaveBeenCalledTimes(1);
  });

  it("keeps the dialog open with the error and the reason", async () => {
    const error = "Chưa ẩn được đánh giá. Vui lòng thử lại sau.";
    vi.mocked(hideReviewAction).mockResolvedValue({ ok: false, error });
    openWith("Spam");
    fireEvent.click(confirm());
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent(error);
    expect(reason()).toHaveValue("Spam");
    expect(toast.success).not.toHaveBeenCalled();
  });
});
