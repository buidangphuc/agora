import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getListing } from "@/lib/gateway/listings";
import { listListingReviews } from "@/lib/gateway/reviews";
import { getPrincipal, hasScope } from "@/lib/gateway/session";

import SellerReviewsPage from "./page";

vi.mock("next/navigation", () => ({
  notFound: vi.fn(() => {
    throw new Error("NOT_FOUND");
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  hasScope: vi.fn(),
}));
vi.mock("@/lib/gateway/listings", () => ({ getListing: vi.fn() }));
vi.mock("@/lib/gateway/reviews", () => ({ listListingReviews: vi.fn() }));
vi.mock("@/features/reviews/actions", () => ({ replyToReviewAction: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("REDIRECT_TO_LOGIN");
  }),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const review = (id: string, over = {}) => ({
  id,
  author: "Lan",
  rating: 2,
  comment: `Nhận xét ${id}`,
  createdAt: "01/12/2026",
  reply: null,
  ...over,
});

const open = async (sp = {}) =>
  render(
    await SellerReviewsPage({
      params: Promise.resolve({ id: "l-1" }),
      searchParams: Promise.resolve(sp),
    }),
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "s-1",
    name: "s",
    scopes: ["listing.write"],
  });
  vi.mocked(hasScope).mockReturnValue(true);
  vi.mocked(getListing).mockResolvedValue({
    id: "l-1",
    title: "Áo thun",
    sellerId: "s-1",
  } as never);
  vi.mocked(listListingReviews).mockResolvedValue({
    reviews: [
      review("r1"),
      review("r2", { reply: { body: "Cảm ơn bạn", createdAt: "02/12/2026" } }),
    ],
    total: 12,
    page: 1,
  });
});

describe("/seller/[id]/reviews", () => {
  it("lists the reviews with a reply or a form", async () => {
    await open();
    expect(listListingReviews).toHaveBeenCalledWith("l-1", 1);
    const [first, second] = screen.getAllByTestId("seller-review");
    expect(within(first).getByText("Nhận xét r1")).toBeInTheDocument();
    expect(within(first).getByLabelText("Phản hồi của shop")).toBeEnabled();
    expect(within(second).getByText("Cảm ơn bạn")).toBeInTheDocument();
    expect(within(second).queryByRole("textbox")).toBeNull();
    expect(screen.getByRole("link", { name: "Trang 2" })).toHaveAttribute(
      "href",
      "/seller/l-1/reviews?page=2",
    );
  });

  it("asks for the page of the address", async () => {
    await open({ page: "2" });
    expect(listListingReviews).toHaveBeenCalledWith("l-1", 2);
  });

  it("says that a listing has no review, or that they cannot be read", async () => {
    vi.mocked(listListingReviews).mockResolvedValue({
      reviews: [],
      total: 0,
      page: 1,
    });
    const { unmount } = await open();
    expect(screen.getByText("Chưa có đánh giá nào")).toBeInTheDocument();
    unmount();
    vi.mocked(listListingReviews).mockResolvedValue(null);
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được đánh giá",
    );
  });

  it("reads no review for another seller", async () => {
    vi.mocked(getListing).mockResolvedValue({
      id: "l-1",
      title: "Áo thun",
      sellerId: "s-2",
    } as never);
    await open();
    expect(screen.getByText("Không có quyền xem")).toBeInTheDocument();
    vi.mocked(getListing).mockResolvedValue(null);
    await expect(open()).rejects.toThrow("NOT_FOUND");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(open()).rejects.toThrow("REDIRECT_TO_LOGIN");
    expect(listListingReviews).not.toHaveBeenCalled();
  });
});
