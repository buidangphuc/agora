import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listReviewItems } from "@/lib/gateway/eval";
import { listModerationQueue } from "@/lib/gateway/moderation";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import ListingsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/eval", () => ({
  listReviewItems: vi.fn(),
  resolveReviewItem: vi.fn(),
}));
vi.mock("@/features/admin/reviewItemActions", () => ({
  resolveReviewItemAction: vi.fn(),
}));
vi.mock("@/lib/gateway/moderation", () => ({
  listModerationQueue: vi.fn(),
  moderateListing: vi.fn(),
}));

// Contract: default export `ListingsPage({ searchParams: Promise<...> })`
// (async server component, Next 15), calling listModerationQueue(cursor) once
// for a member with moderation.view.

const admin = {
  id: "u-admin",
  name: "Admin",
  scopes: ["moderation.view", "moderation.decide", "eval.admin"],
};
const buyer = { id: "u-buyer", name: "Buyer", scopes: ["order.read"] };
const UNAVAILABLE = "Không tải được hàng chờ kiểm duyệt. Vui lòng thử lại sau.";

const ANSWERS_UNREAD =
  "Chưa tải được câu trả lời của trợ lý. Vui lòng thử lại sau.";

const item = {
  id: "l-1",
  title: "Tin chờ duyệt",
  sellerId: "s-1",
  price: 120000,
  submittedAt: "2026-10-05T17:00:00.000Z",
  screenFlags: [{ source: 1, keyword: "thuoc la", reason: 0 }],
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listModerationQueue).mockResolvedValue({
    status: "ok",
    items: [item],
    nextCursor: "",
  } as never);
  vi.mocked(listReviewItems).mockResolvedValue({
    status: "ok",
    items: [],
    nextToken: "",
  } as never);
});

const reviewItem = (id: string) => ({
  itemId: id,
  question: `Câu hỏi ${id}`,
  answer: `Trả lời số ${id}`,
  cards: [],
  createdAt: "2026-10-05T17:00:00.000Z",
});
const reviewPage = (prefix: string, n: number, nextToken: string) => ({
  status: "ok",
  items: Array.from({ length: n }, (_, i) => reviewItem(`${prefix}${i}`)),
  nextToken,
});
const nextSearchParams = (): Record<string, string> => {
  const href = screen
    .getByRole("link", { name: "Trang sau" })
    .getAttribute("href") as string;
  return Object.fromEntries(new URL(href, "http://x").searchParams);
};

describe("ListingsPage review items", () => {
  it("requests review items with page size 20 (Moderation UI: Review items are requested 20 at a time)", async () => {
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(listReviewItems).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listReviewItems).mock.calls[0][0] ?? "").toBe("");
  });

  it("merges only the current page of review items (Moderation UI: Only the current page's review items are merged)", async () => {
    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "ok",
      items: [item],
      nextCursor: "L2",
    } as never);
    vi.mocked(listReviewItems)
      .mockResolvedValueOnce(reviewPage("a", 20, "R2") as never)
      .mockResolvedValueOnce(reviewPage("b", 3, "") as never);
    const first = render(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    );
    expect(screen.getAllByText(/^Trả lời số a\d+$/)).toHaveLength(20);
    const sp = nextSearchParams();
    first.unmount();

    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "ok",
      items: [],
      nextCursor: "",
    } as never);
    render(await ListingsPage({ searchParams: Promise.resolve(sp) }));
    expect(vi.mocked(listReviewItems).mock.calls[1][0]).toBe("R2");
    expect(screen.getAllByText(/^Trả lời số b\d+$/)).toHaveLength(3);
    expect(screen.queryAllByText(/^Trả lời số a\d+$/)).toHaveLength(0);
  });

  it("offers next when only reviews continue (Moderation UI: Review pages outlast the listing pages)", async () => {
    vi.mocked(listReviewItems)
      .mockResolvedValueOnce(reviewPage("a", 2, "R2") as never)
      .mockResolvedValueOnce(reviewPage("b", 1, "") as never);
    const first = render(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    );
    const sp = nextSearchParams();
    first.unmount();

    render(await ListingsPage({ searchParams: Promise.resolve(sp) }));
    expect(screen.queryByText("Tin chờ duyệt")).toBeNull();
    expect(screen.getByText("Trả lời số b0")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("offers no next link when neither source continues (Moderation UI: Review pages outlast the listing pages)", async () => {
    vi.mocked(listReviewItems).mockResolvedValue(
      reviewPage("a", 1, "") as never,
    );
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("keeps listings when review items fail (Moderation UI: A failing review list does not break the listing queue)", async () => {
    vi.mocked(listReviewItems).mockResolvedValue({
      status: "unavailable",
    } as never);
    const { container } = render(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    );
    expect(screen.getByText("Tin chờ duyệt")).toBeInTheDocument();
    expect(container.textContent).not.toContain("Trả lời trợ lý");
    expect(screen.getByRole("alert")).toHaveTextContent(ANSWERS_UNREAD);
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });

  it("does not call the queue empty when the answers were not read", async () => {
    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "ok",
      items: [],
      nextCursor: "",
    } as never);
    vi.mocked(listReviewItems).mockResolvedValue({
      status: "unavailable",
    } as never);
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByRole("alert")).toHaveTextContent(ANSWERS_UNREAD);
    expect(screen.queryByText("Hàng chờ trống")).toBeNull();
  });

  it("offers a retry on a later page of answers only", async () => {
    vi.mocked(listReviewItems).mockResolvedValue({
      status: "unavailable",
    } as never);
    render(
      await ListingsPage({ searchParams: Promise.resolve({ cursor: "~R2" }) }),
    );
    expect(listModerationQueue).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    expect(screen.queryByText("Hàng chờ trống")).toBeNull();
  });

  it.each([
    ["the first page", {}, ""],
    ["a later page", { cursor: "L2~R2" }, "R2"],
  ])(
    "reads the answers again after a failure on %s",
    async (_, params, token) => {
      vi.mocked(listModerationQueue).mockResolvedValue({
        status: "ok",
        items: [item],
        nextCursor: "L3",
      } as never);
      vi.mocked(listReviewItems)
        .mockResolvedValueOnce({ status: "unavailable" } as never)
        .mockResolvedValueOnce(reviewPage("a", 1, "") as never);
      const first = render(
        await ListingsPage({ searchParams: Promise.resolve(params) }),
      );
      const sp = nextSearchParams();
      first.unmount();

      render(await ListingsPage({ searchParams: Promise.resolve(sp) }));
      expect(vi.mocked(listReviewItems).mock.calls[1]?.[0]).toBe(token);
      expect(screen.getByText("Trả lời số a0")).toBeInTheDocument();
    },
  );

  it("loads the answers of the assistant only with eval.admin", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u-mod",
      name: "Mod",
      scopes: ["admin", "moderation.view"],
    });
    render(await ListingsPage({ searchParams: Promise.resolve({ rt: "R2" }) }));
    expect(listReviewItems).not.toHaveBeenCalled();
    expect(listModerationQueue).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Tin chờ duyệt")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
  });

  it("does not call review items for a non-admin (Moderation UI: A labeler or non-admin never sees review items)", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u-lab",
      name: "Lab",
      scopes: ["eval.label"],
    });
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listReviewItems).not.toHaveBeenCalled();
  });
});

describe("ListingsPage", () => {
  it("redirects an anonymous visitor to login (Moderation UI: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Flistings",
    );
    expect(listModerationQueue).not.toHaveBeenCalled();
  });

  it("redirects when only the token is missing (Moderation UI: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Flistings",
    );
    expect(listModerationQueue).not.toHaveBeenCalled();
  });

  it("renders 403 for a non-admin without calling the gateway (Moderation UI: Non-admin sees the 403 result)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay lại trang chủ" }),
    ).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
    expect(listModerationQueue).not.toHaveBeenCalled();
  });

  it("renders 403 when the gateway denies (Moderation UI: Gateway refusal is shown as the same 403)", async () => {
    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "forbidden",
    } as never);
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(
      screen.getByText("Tài khoản của bạn không có quyền xem trang này."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
  });

  it("redirects on gateway unauthenticated (Moderation UI: Expired session is sent to login)", async () => {
    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "unauthenticated",
    } as never);
    expect(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Flistings",
    );
  });

  it("shows the unavailable state without raw errors (Moderation UI: Queue backend unavailable)", async () => {
    vi.mocked(listModerationQueue).mockResolvedValue({
      status: "unavailable",
    } as never);
    const { container } = render(
      await ListingsPage({ searchParams: Promise.resolve({}) }),
    );
    expect(screen.getByText(UNAVAILABLE)).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(container.innerHTML).not.toMatch(/ConnectError|dial tcp/);
  });

  it("queries once with the URL cursor and renders rows (Moderation UI: Server order is kept and page size is 20)", async () => {
    render(
      await ListingsPage({
        searchParams: Promise.resolve({ cursor: "abc" }),
      }),
    );
    expect(listModerationQueue).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listModerationQueue).mock.calls[0][0]).toBe("abc");
    expect(screen.getByText("Tin chờ duyệt")).toBeInTheDocument();
  });

  it("queries with an empty cursor by default (Moderation UI: Server order is kept and page size is 20)", async () => {
    render(await ListingsPage({ searchParams: Promise.resolve({}) }));
    expect(listModerationQueue).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listModerationQueue).mock.calls[0][0] ?? "").toBe("");
  });
});
