import { ReviewRejectReason } from "@fe-platform/contract/platform/eval/v1/eval_pb";
import { ScreenFlagSource } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  MODERATION_FORBIDDEN_WORDS,
  forbiddenMatches,
  visibleText,
} from "@/test/forbiddenWords";
import { formatMoney } from "@fe-platform/contract/views/money";
import { ModerationQueueView } from "./ModerationQueueView";
import { moderateListingAction } from "./moderationActions";
import { resolveReviewItemAction } from "./reviewItemActions";

// Contract under test (implementer creates src/features/admin/ModerationQueueView.tsx):
//   <ModerationQueueView items nextCursor basePath tab? />
//   items: { id, title, sellerId, price, submittedAt /*ISO*/, screenFlags: ViewScreenFlag[] }[]
//   nextCursor: "" = last page. basePath: "/admin/listings".
//   tab?: when set, kept in the "Trang sau" href (?tab=<tab>&cursor=<c>).
//   Each row has buttons "Duyệt" (calls moderateListingAction(id,"approve",UNSPECIFIED,"")),
//   "Từ chối" and "Khóa" (open ModerateDialog). Everything is rendered as text.

vi.mock("./moderationActions", () => ({ moderateListingAction: vi.fn() }));
vi.mock("./reviewItemActions", () => ({ resolveReviewItemAction: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const item = (over: Record<string, unknown> = {}) => ({
  id: "l-1",
  title: "Thuốc lá lậu",
  sellerId: "s-1",
  price: 120000,
  submittedAt: "2026-10-05T17:00:00.000Z",
  screenFlags: [
    {
      source: ScreenFlagSource.KEYWORD,
      keyword: "thuoc la",
      reason: ModerationReason.UNSPECIFIED,
    },
    {
      source: ScreenFlagSource.AI,
      keyword: "",
      reason: ModerationReason.OTHER,
    },
  ],
  ...over,
});

const base = {
  items: [item()],
  nextCursor: "",
  basePath: "/admin/listings",
  canDecide: true,
};

describe("ModerationQueueView", () => {
  it("renders one row with flags and UTC+7 time (Moderation UI: Rows show title, seller, price, submission time and flags)", () => {
    render(<ModerationQueueView {...base} />);
    const rows = screen.getAllByRole("row");
    expect(rows).toHaveLength(2);
    const text = rows[1].textContent ?? "";
    expect(text).toContain("Thuốc lá lậu");
    expect(text).toContain("s-1");
    expect(text).toContain(formatMoney(120000));
    expect(text).toContain("2026-10-06 00:00:00");
    expect(text).toContain("Từ khóa: thuoc la");
    expect(text).toContain("AI: Khác");
    for (const h of [
      "Tin đăng",
      "Người bán",
      "Giá",
      "Gửi lúc",
      "Cờ kiểm tra",
      "Thao tác",
    ]) {
      expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument();
    }
  });

  it("keeps the order it is given (Moderation UI: Rows show title, seller, price, submission time and flags)", () => {
    render(
      <ModerationQueueView
        {...base}
        items={[
          item({ id: "a", title: "Cũ nhất" }),
          item({ id: "b", title: "Giữa" }),
          item({ id: "c", title: "Mới nhất" }),
        ]}
      />,
    );
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Cũ nhất"),
      expect.stringContaining("Giữa"),
      expect.stringContaining("Mới nhất"),
    ]);
  });

  it("next link hides on the last page (Moderation UI: Next link carries the cursor)", () => {
    const { rerender } = render(
      <ModerationQueueView {...base} nextCursor="20" />,
    );
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/listings?cursor=20&page=2",
    );
    rerender(<ModerationQueueView {...base} nextCursor="" />);
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("next link uses the listings path (Moderation UI: Next link carries the cursor)", () => {
    render(
      <ModerationQueueView
        items={[item()]}
        nextCursor="20"
        basePath="/admin/listings"
        canDecide
      />,
    );
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/listings?cursor=20&page=2",
    );
  });

  it("draws no decision without moderation.decide", () => {
    render(<ModerationQueueView {...base} canDecide={false} />);
    expect(screen.getByText("Thuốc lá lậu")).toBeInTheDocument();
    for (const name of ["Duyệt", "Từ chối", "Khóa"])
      expect(screen.queryByRole("button", { name })).toBeNull();
    expect(screen.queryByRole("columnheader", { name: "Thao tác" })).toBeNull();
  });

  it("shows the empty state (Moderation UI: Empty queue)", () => {
    render(<ModerationQueueView {...base} items={[]} />);
    expect(screen.getByText("Hàng chờ trống")).toBeInTheDocument();
    expect(screen.queryAllByRole("row").length).toBeLessThanOrEqual(1);
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
  });

  it("escapes titles and flags (Moderation UI: Markup in a title or flag is shown as text)", () => {
    const { container } = render(
      <ModerationQueueView
        {...base}
        items={[
          item({
            title: "<script>alert(1)</script>",
            screenFlags: [
              {
                source: ScreenFlagSource.KEYWORD,
                keyword: "<img src=x onerror=alert(1)>",
                reason: ModerationReason.UNSPECIFIED,
              },
            ],
          }),
        ]}
      />,
    );
    expect(screen.getByText("<script>alert(1)</script>")).toBeInTheDocument();
    expect(container.querySelectorAll("script")).toHaveLength(0);
    expect(container.querySelectorAll("img")).toHaveLength(0);
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
  });

  it("Duyệt sends one approve call for the row (Moderation UI: Approve publishes and removes the row)", async () => {
    vi.mocked(moderateListingAction).mockResolvedValue({
      ok: true,
      message: "Đã duyệt tin đăng.",
    });
    render(<ModerationQueueView {...base} />);
    fireEvent.click(screen.getByRole("button", { name: "Duyệt" }));
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận duyệt" }));
    await waitFor(() => expect(moderateListingAction).toHaveBeenCalledTimes(1));
    expect(moderateListingAction).toHaveBeenCalledWith(
      "l-1",
      "approve",
      ModerationReason.UNSPECIFIED,
      "",
    );
  });

  it("Từ chối and Khóa open the dialog without calling the action (Moderation UI: Reject needs a reason code)", () => {
    render(<ModerationQueueView {...base} />);
    fireEvent.click(screen.getByRole("button", { name: "Từ chối" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(moderateListingAction).not.toHaveBeenCalled();
  });
});

// Contract under test (task 1.7): <ModerationQueueView ... reviewItems? />
//   reviewItems: { itemId, question, answer, cards: {title, price, currency,
//   imageUrl}[], createdAt }[]; each renders as a row typed "Trả lời trợ lý"
//   with the answer and the cards; "Duyệt" calls
//   resolveReviewItemAction(itemId, "pass", 0, ""), "Từ chối" opens a dialog with
//   "Lý do" and "Từ chối câu trả lời", which calls
//   resolveReviewItemAction(itemId, "fail", reason); "Cần nhập lý do" is shown
//   for a blank reason without calling. Resolved rows leave the table.

const forbidden = (text: string) =>
  forbiddenMatches(text, MODERATION_FORBIDDEN_WORDS);

const review = (over: Record<string, unknown> = {}) => ({
  itemId: "r-1",
  question: "Có căn hộ nào gần trường không?",
  answer: "Có hai căn gần trường quốc tế.",
  cards: [
    {
      title: "Căn hộ Sunrise",
      price: 3200000000,
      currency: "VND",
      imageUrl: "https://img.example/a.jpg",
    },
    {
      title: "Căn hộ Riverside",
      price: 2800000000,
      currency: "VND",
      imageUrl: "https://img.example/b.jpg",
    },
  ],
  createdAt: "2026-10-05T17:00:00.000Z",
  ...over,
});

const assistantRows = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .filter((r) => (r.textContent ?? "").includes("Trả lời trợ lý"));

describe("ModerationQueueView review items", () => {
  it("renders assistant replies as an ordinary item type (Moderation UI: A reply appears as an item next to listings)", () => {
    const { container } = render(
      <ModerationQueueView
        {...base}
        items={[item({ title: "Nhà phố Quận 1", screenFlags: [] })]}
        basePath="/admin/listings"
        reviewItems={[review()] as never}
      />,
    );
    expect(screen.getAllByRole("row")).toHaveLength(3);
    const rows = assistantRows();
    expect(rows).toHaveLength(1);
    const text = rows[0].textContent ?? "";
    expect(text).toContain("Có hai căn gần trường quốc tế.");
    expect(text).toContain("Căn hộ Sunrise");
    expect(text).toContain("Căn hộ Riverside");
    expect(rows[0].querySelectorAll("img")).toHaveLength(2);
    expect(forbidden(visibleText(container))).toHaveLength(0);
  });

  it("matches forbidden words as whole words in visible text (Moderation UI: Forbidden words match whole words only)", () => {
    const { container } = render(
      <ModerationQueueView
        {...base}
        items={[item({ title: "Passport holder", screenFlags: [] })]}
        reviewItems={[review()] as never}
      />,
    );
    expect(forbidden(visibleText(container))).toHaveLength(0);
    expect(forbidden("Pass")).toHaveLength(1);
    expect(forbidden("Passport")).toHaveLength(0);
  });

  it("renders unchanged without review items (Moderation UI: An empty review list changes nothing)", () => {
    const a = render(<ModerationQueueView {...base} />);
    const without = a.container.innerHTML;
    a.unmount();
    const b = render(
      <ModerationQueueView {...base} reviewItems={[] as never} />,
    );
    expect(b.container.innerHTML).toBe(without);
  });

  it("approves a reply and the row leaves the queue (Moderation UI: Approve resolves the reply as a pass)", async () => {
    vi.mocked(resolveReviewItemAction).mockResolvedValue({
      ok: true,
      message: "Đã duyệt.",
    } as never);
    render(
      <ModerationQueueView
        {...base}
        items={[]}
        reviewItems={[review()] as never}
      />,
    );
    const { within } = await import("@testing-library/react");
    fireEvent.click(
      within(assistantRows()[0]).getByRole("button", { name: "Duyệt" }),
    );
    await waitFor(() =>
      expect(resolveReviewItemAction).toHaveBeenCalledWith(
        "r-1",
        "pass",
        0,
        "",
      ),
    );
    expect(resolveReviewItemAction).toHaveBeenCalledTimes(1);
    expect(moderateListingAction).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(screen.queryByText("Có hai căn gần trường quốc tế.")).toBeNull(),
    );
  });

  it("rejects a reply with a reason (Moderation UI: Reject with a reason resolves the reply as a fail)", async () => {
    vi.mocked(resolveReviewItemAction).mockResolvedValue({
      ok: true,
      message: "Đã từ chối.",
    } as never);
    render(
      <ModerationQueueView
        {...base}
        items={[]}
        reviewItems={[review()] as never}
      />,
    );
    const { within } = await import("@testing-library/react");
    fireEvent.click(
      within(assistantRows()[0]).getByRole("button", { name: "Từ chối" }),
    );
    fireEvent.change(screen.getByLabelText(/Lý do/), {
      target: { value: String(ReviewRejectReason.WRONG_FACT) },
    });
    fireEvent.click(
      screen.getByRole("button", { name: "Từ chối câu trả lời" }),
    );
    await waitFor(() =>
      expect(resolveReviewItemAction).toHaveBeenCalledWith(
        "r-1",
        "fail",
        ReviewRejectReason.WRONG_FACT,
        "",
      ),
    );
    expect(resolveReviewItemAction).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(screen.queryByText("Có hai căn gần trường quốc tế.")).toBeNull(),
    );
  });

  it("refuses a reject without a reason (Moderation UI: Reject without a reason is refused)", async () => {
    render(
      <ModerationQueueView
        {...base}
        items={[]}
        reviewItems={[review()] as never}
      />,
    );
    const { within } = await import("@testing-library/react");
    fireEvent.click(
      within(assistantRows()[0]).getByRole("button", { name: "Từ chối" }),
    );
    fireEvent.change(screen.getByLabelText(/Lý do/), {
      target: { value: String(ReviewRejectReason.OTHER) },
    });
    expect(
      screen.getByRole("button", { name: "Từ chối câu trả lời" }),
    ).toBeDisabled();
    expect(resolveReviewItemAction).not.toHaveBeenCalled();
  });

  it("drops a reply resolved elsewhere without touching other rows (Moderation UI: A reply already resolved elsewhere is dropped)", async () => {
    vi.mocked(resolveReviewItemAction).mockResolvedValue({
      ok: true,
      message: "Mục đã được xử lý",
    } as never);
    render(
      <ModerationQueueView
        {...base}
        reviewItems={
          [
            review(),
            review({ itemId: "r-2", answer: "Trả lời thứ hai." }),
          ] as never
        }
      />,
    );
    const { within } = await import("@testing-library/react");
    fireEvent.click(
      within(assistantRows()[0]).getByRole("button", { name: "Duyệt" }),
    );
    await waitFor(() =>
      expect(screen.queryByText("Có hai căn gần trường quốc tế.")).toBeNull(),
    );
    expect(screen.getByText("Trả lời thứ hai.")).toBeInTheDocument();
    expect(screen.getByText("Thuốc lá lậu")).toBeInTheDocument();
  });
});

describe("ModerationQueueView accessibility", () => {
  it.each(["Từ chối", "Khóa"])(
    "the queue and the dialog of %s without a reason have no axe violations",
    async (decision) => {
      render(<ModerationQueueView {...base} nextCursor="20" />);
      expect(await violations(document.body)).toEqual([]);
      fireEvent.click(screen.getByRole("button", { name: decision }));
      expect(
        await screen.findByRole("button", { name: "Xác nhận" }),
      ).toBeDisabled();
      expect(await violations(document.body)).toEqual([]);
    },
  );
});
