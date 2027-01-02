import {
  HideReviewReason,
  UnhideReviewReason,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import {
  act,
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
import { hideReviewAction, unhideReviewAction } from "./reviewActions";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("./reviewActions", () => ({
  hideReviewAction: vi.fn(),
  unhideReviewAction: vi.fn(),
}));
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
      canHide
      total={rows.length}
      rows={rows}
      {...extra}
    />,
  );

const hideButton = () => screen.getByRole("button", { name: "Ẩn" });
const dialog = () => screen.getByRole("dialog", { name: "Ẩn đánh giá" });
const reason = () => within(dialog()).getByLabelText(/Lý do ẩn/);
const confirm = () =>
  within(dialog()).getByRole("button", { name: "Ẩn đánh giá" });

const note = () => within(dialog()).getByLabelText(/Ghi chú/);

function openWith(text: string, code = HideReviewReason.OTHER) {
  show([row()]);
  fireEvent.click(hideButton());
  fireEvent.change(reason(), { target: { value: String(code) } });
  fireEvent.change(note(), { target: { value: text } });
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

describe("ReviewsView without review.hide", () => {
  it("draws no hide or show without review.hide", () => {
    for (const hidden of [false, true]) {
      show([row()], { canHide: false, hidden });
      expect(screen.getByText("Hàng kém")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Ẩn" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Hiện lại" })).toBeNull();
      expect(
        screen.queryByRole("columnheader", { name: "Thao tác" }),
      ).toBeNull();
      cleanup();
    }
  });
});

describe("ReviewsView hide dialog", () => {
  it("says that a hidden review can be shown again", () => {
    show([row()]);
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(hideButton());
    expect(dialog()).toHaveTextContent("Có thể hiện lại ở mục Đã ẩn");
    expect(dialog()).not.toHaveTextContent("Không thể hoàn tác");
  });

  it("does not hide without a reason", () => {
    openWith("   ");
    expect(confirm()).toBeDisabled();
    fireEvent.click(confirm());
    expect(hideReviewAction).not.toHaveBeenCalled();
  });

  it("does not hide without a reason code", () => {
    show([row()]);
    fireEvent.click(hideButton());
    expect(confirm()).toBeDisabled();
  });

  it("cuts the note at 500 characters", async () => {
    vi.mocked(hideReviewAction).mockResolvedValue({ ok: true, message: "ok" });
    openWith("a".repeat(501));
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(hideReviewAction).toHaveBeenCalledWith(
        "r1",
        HideReviewReason.OTHER,
        "a".repeat(500),
      ),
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
    expect(hideReviewAction).toHaveBeenCalledWith(
      "r1",
      HideReviewReason.OTHER,
      "Spam quảng cáo",
    );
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
    const cancel = within(dialog()).getByRole("button", { name: "Hủy" });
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
    expect(note()).toHaveValue("Spam");
    expect(toast.success).not.toHaveBeenCalled();
  });
});

describe("ReviewsView hidden view", () => {
  const hidden = row({
    hiddenAt: "2026-12-25T03:00:00.000Z",
    hideReason: "Spam quảng cáo",
  });
  const showHidden = (rows = [hidden], extra = {}) =>
    show(rows, { hidden: true, ...extra });
  const unhideButton = () => screen.getByRole("button", { name: "Hiện lại" });
  const unhideDialog = () =>
    screen.getByRole("dialog", { name: "Hiện lại đánh giá" });

  function unhideWith(text: string) {
    showHidden();
    fireEvent.click(unhideButton());
    fireEvent.change(within(unhideDialog()).getByLabelText(/Lý do hiện lại/), {
      target: { value: String(UnhideReviewReason.OTHER) },
    });
    fireEvent.change(within(unhideDialog()).getByLabelText(/Ghi chú/), {
      target: { value: text },
    });
    fireEvent.click(
      within(unhideDialog()).getByRole("button", { name: "Hiện lại đánh giá" }),
    );
  }

  it("lists the hidden reviews with the time and the reason", () => {
    showHidden([hidden], { page: 1, total: 45 });
    expect(screen.getByText("2026-12-25 10:00")).toBeInTheDocument();
    expect(screen.getByText("Spam quảng cáo")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Ẩn" })).toBeNull();
    expect(screen.queryByLabelText("Số sao")).toBeNull();
    expect(screen.getByRole("link", { name: "Trang 2" })).toHaveAttribute(
      "href",
      "/admin/reviews?listing=l-1&view=hidden&page=2",
    );
  });

  it("links the two views once a listing is chosen", () => {
    showHidden();
    expect(screen.getByRole("link", { name: "Đã ẩn" })).toHaveAttribute(
      "aria-current",
      "true",
    );
    expect(screen.getByRole("link", { name: "Đang hiện" })).toHaveAttribute(
      "href",
      "/admin/reviews?listing=l-1",
    );
    cleanup();
    show([], { listing: "" });
    expect(screen.queryByRole("link", { name: "Đã ẩn" })).toBeNull();
  });

  it("does not show a review again without a reason", () => {
    unhideWith("   ");
    expect(
      within(unhideDialog()).getByRole("button", { name: "Hiện lại đánh giá" }),
    ).toBeDisabled();
    expect(unhideReviewAction).not.toHaveBeenCalled();
  });

  it("closes with a toast after the review is shown again", async () => {
    vi.mocked(unhideReviewAction).mockResolvedValue({
      ok: true,
      message: "Đã hiện lại đánh giá.",
    });
    unhideWith("Ẩn nhầm");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(unhideReviewAction).toHaveBeenCalledWith(
      "r1",
      UnhideReviewReason.OTHER,
      "Ẩn nhầm",
    );
    expect(hideReviewAction).not.toHaveBeenCalled();
    expect(toast.success).toHaveBeenCalledWith("Đã hiện lại đánh giá.");
  });

  it("keeps the dialog open when the review cannot be shown again", async () => {
    const error = "Chưa hiện lại được đánh giá. Vui lòng thử lại sau.";
    vi.mocked(unhideReviewAction).mockResolvedValue({ ok: false, error });
    unhideWith("Ẩn nhầm");
    expect(await within(unhideDialog()).findByRole("alert")).toHaveTextContent(
      error,
    );
  });
});

it("removes the link of a hidden picture when it has ended", () => {
  vi.useFakeTimers();
  show([row({ photos: ["https://s.test/e?X-Amz-Expires=300"] })]);
  expect(screen.getByRole("link", { name: "Ảnh 1" })).toBeInTheDocument();
  act(() => vi.advanceTimersByTime(300_000));
  expect(screen.queryByRole("link", { name: "Ảnh 1" })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Ảnh đã hết hạn xem. Tải lại" }),
  ).toBeInTheDocument();
  vi.useRealTimers();
});
