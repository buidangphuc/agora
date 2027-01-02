import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listHiddenReviews, listReviews } from "@/lib/gateway/reviews";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import ReviewsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/reviews", () => ({
  listReviews: vi.fn(),
  hideReview: vi.fn(),
  listHiddenReviews: vi.fn(),
  unhideReview: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const EMPTY = "Không có đánh giá nào.";
const open = async (sp = {}) =>
  render(await ReviewsPage({ searchParams: Promise.resolve(sp) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["review.view", "review.hide"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listReviews).mockResolvedValue({
    status: "ok",
    items: [],
    total: 0,
    page: 1,
  });
});

describe("ReviewsPage", () => {
  it("lists the reviews of the listing with the filter and the page", async () => {
    vi.mocked(listReviews).mockResolvedValue({
      status: "ok",
      items: [
        {
          id: "r1",
          author: "Lan",
          rating: 2,
          comment: "Hàng kém",
          photos: [],
          verified: true,
          createdAt: "2026-12-01T17:30:00.000Z",
        },
      ],
      total: 21,
      page: 2,
    });
    await open({ listing: "l-1", rating: "2", page: "2" });
    expect(listReviews).toHaveBeenCalledTimes(1);
    expect(listReviews).toHaveBeenCalledWith("l-1", 2, 2);
    expect(screen.getByText("Hàng kém")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Ẩn" })).toBeEnabled();
    expect(screen.queryByText(EMPTY)).toBeNull();
  });

  it("reads the hidden reviews in the hidden view", async () => {
    vi.mocked(listHiddenReviews).mockResolvedValue({
      status: "ok",
      items: [
        {
          id: "r1",
          author: "Lan",
          rating: 1,
          comment: "Mua ngay tại shop khác",
          photos: [],
          verified: true,
          createdAt: "2026-12-01T17:30:00.000Z",
          hiddenAt: "2026-12-25T03:00:00.000Z",
          hideReason: "Spam quảng cáo",
        },
      ],
      total: 1,
      page: 1,
    });
    await open({ listing: "l-1", view: "hidden" });
    expect(listHiddenReviews).toHaveBeenCalledWith("l-1", 1);
    expect(listReviews).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Hiện lại" })).toBeEnabled();
  });

  it("asks for a listing id before it reads anything", async () => {
    await open();
    expect(screen.getByLabelText("Mã tin đăng")).toHaveValue("");
    expect(
      screen.getByText("Nhập mã tin đăng để xem đánh giá."),
    ).toBeInTheDocument();
    expect(screen.queryByText(EMPTY)).toBeNull();
    expect(listReviews).not.toHaveBeenCalled();
  });

  it("says that a listing has no review", async () => {
    await open({ listing: "l-1" });
    expect(screen.getByText(EMPTY)).toBeInTheDocument();
  });

  it("reads no review without review.view", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    await open({ listing: "l-1" });
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listReviews).not.toHaveBeenCalled();
  });

  it("draws no hide for a member who only reads", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["review.view"],
    });
    vi.mocked(listReviews).mockResolvedValue({
      status: "ok",
      items: [
        {
          id: "r1",
          author: "Lan",
          rating: 2,
          comment: "Hàng kém",
          photos: [],
          verified: true,
          createdAt: "2026-12-01T17:30:00.000Z",
        },
      ],
      total: 1,
      page: 1,
    });
    await open({ listing: "l-1" });
    expect(screen.getByText("Hàng kém")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Ẩn" })).toBeNull();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(listReviews).mockResolvedValue({ status: "unauthenticated" });
    await open({ listing: "l-1" });
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Freviews",
    );
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open({ listing: "l-1" });
    expect(redirect).toHaveBeenCalledTimes(2);
    expect(listReviews).toHaveBeenCalledTimes(1);
  });

  it("shows the refusal of the gateway", async () => {
    vi.mocked(listReviews).mockResolvedValue({ status: "forbidden" });
    await open({ listing: "l-1" });
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
  });

  it("shows an error instead of an empty list when the list fails", async () => {
    vi.mocked(listReviews).mockResolvedValue({ status: "unavailable" });
    await open({ listing: "l-1" });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách đánh giá. Vui lòng thử lại sau.",
    );
    expect(screen.queryByText(EMPTY)).toBeNull();
  });
});
