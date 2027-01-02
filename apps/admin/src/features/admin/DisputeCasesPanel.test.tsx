import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resolveDisputeAction } from "@/features/dispute/actions";
import type { ViewDispute } from "@/lib/gateway/disputes";

import { DisputeCasesPanel } from "./DisputeCasesPanel";

const nav = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: nav.push, replace: nav.replace, refresh: vi.fn() }),
}));
vi.mock("@/features/dispute/actions", () => ({
  resolveDisputeAction: vi.fn(),
  createDisputeAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

// Contract under test (implementer creates src/features/admin/DisputeCasesPanel.tsx,
// a client component):
//   <DisputeCasesPanel disputes nextCursor status detail? canDecide />
//   disputes: ViewDispute[] rendered in the given order (server order, oldest first)
//   status: "open" | "investigating" | "resolved" | "rejected" (current URL filter)
//   detail?: ViewDispute (deep link, rendered with its own actions)
//   Filter links "Đang chờ xử lý" / "Đang điều tra" / "Đã giải quyết" / "Đã từ chối" ->
//     /admin/disputes?status=open|investigating|resolved|rejected
//   Next link "Trang sau": /admin/disputes?status=<status>&cursor=<c>
//   Action buttons per dispute: "Bắt đầu điều tra", "Cập nhật ghi chú", "Giải quyết", "Từ chối".
//   Note field: textarea labelled "Ghi chú xử lý" (sent as `resolution`).
//   Ruling field (opened dispute only): <select> labelled "Phán quyết"
//     with values "" | "BUYER_FAVOUR" ("Người mua thắng") | "SELLER_FAVOUR" ("Người bán thắng").
//   Buyer-favour shows a confirmation with buttons "Xác nhận" and "Hủy".
//   Actions call resolveDisputeAction({ disputeId, status, resolution, ruling?, awardedValue }) and on
//   { ok: true } navigate with router.push(`/admin/disputes?dispute=<id>`);
//   on { ok: false, error } the error is shown as text and nothing navigates.

const dispute = (over: Partial<ViewDispute> = {}): ViewDispute => ({
  id: "d-1",
  orderId: "o-1",
  claimantId: "u-buyer",
  defendantId: "u-seller",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r-1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  awardedValue: 0,
  awardLimit: 0,
  awardFixed: false,
  createdAt: "2026-10-20T00:00:00.000Z",
  ...over,
});

const investigating = (over: Partial<ViewDispute> = {}) =>
  dispute({ status: "INVESTIGATING", ...over });

const NOW = Date.parse("2026-10-26T00:00:00.000Z");

const base = {
  disputes: [dispute()],
  nextCursor: "",
  status: "open" as const,
  now: NOW,
};

const confirmText = (amount: string) =>
  `Xác nhận người mua thắng và được nhận ${amount}? Đơn trả trực tuyến sẽ được hoàn tiền. Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua xác nhận.`;
const WHOLE =
  " Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết.";
const SETTLED = "Người mua đã xác nhận nhận tiền. Chỉ còn việc đóng khiếu nại.";
const AMOUNT = "Số tiền người mua được nhận";
const REFUSE =
  "Từ chối khiếu nại này? Khiếu nại sẽ đóng và người mua đọc được ghi chú xử lý.";
const SELLER_WINS =
  "Xác nhận người bán thắng? Khiếu nại sẽ đóng và người mua không được nhận thêm tiền.";

const opened = (over: Partial<ViewDispute> = {}, settled = false) =>
  render(
    <DisputeCasesPanel
      canDecide
      {...base}
      disputes={[]}
      detail={investigating({ awardLimit: 200000, ...over })}
      settled={settled}
    />,
  );

const resolved = () =>
  vi.mocked(resolveDisputeAction).mockResolvedValue({
    ok: true,
    data: dispute({ status: "RESOLVED", ruling: "BUYER_FAVOUR" }),
  });

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const click = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

function pickRuling(value: string) {
  fireEvent.change(screen.getByLabelText("Phán quyết"), { target: { value } });
}

describe("DisputeCasesPanel", () => {
  it("keeps the server order and applies the status filter (Admin disputes: Status filter and server order)", () => {
    const rows = [
      dispute({ id: "d-a", reason: "Lý do thứ nhất" }),
      dispute({ id: "d-b", reason: "Lý do thứ hai" }),
      dispute({ id: "d-c", reason: "Lý do thứ ba" }),
    ].map((d) => ({
      ...d,
      status: "INVESTIGATING" as const,
    }));
    const { container } = render(
      <DisputeCasesPanel
        canDecide
        now={NOW}
        disputes={rows}
        nextCursor=""
        status="investigating"
      />,
    );
    const text = container.textContent ?? "";
    const a = text.indexOf("Lý do thứ nhất");
    const b = text.indexOf("Lý do thứ hai");
    const c = text.indexOf("Lý do thứ ba");
    expect(a).toBeGreaterThanOrEqual(0);
    expect(b).toBeGreaterThan(a);
    expect(c).toBeGreaterThan(b);
    const hrefs = [
      ["Đang chờ xử lý", "open"],
      ["Đang điều tra", "investigating"],
      ["Đã giải quyết", "resolved"],
      ["Đã từ chối", "rejected"],
    ];
    for (const [name, s] of hrefs) {
      expect(screen.getByRole("link", { name })).toHaveAttribute(
        "href",
        `/admin/disputes?status=${s}`,
      );
    }
  });

  it("builds the next link from the filter and cursor (Admin disputes: Next page link carries the cursor)", () => {
    const { rerender } = render(
      <DisputeCasesPanel canDecide {...base} status="open" nextCursor="c2" />,
    );
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/disputes?status=open&cursor=c2&page=2",
    );
    rerender(
      <DisputeCasesPanel canDecide {...base} status="open" nextCursor="" />,
    );
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("shows the empty state (Admin disputes: Admin tab has no disputes)", () => {
    render(<DisputeCasesPanel canDecide {...base} disputes={[]} />);
    expect(screen.getByText("Không có khiếu nại nào")).toBeInTheDocument();
  });

  it("links only http and https evidence (Admin disputes: Row detail and unsafe evidence URL)", () => {
    const { container } = render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[
          dispute({
            evidenceUrls: ["https://x.test/a.jpg", "javascript:alert(1)"],
          }),
        ]}
      />,
    );
    const safe = Array.from(container.querySelectorAll("a")).filter(
      (a) => a.getAttribute("href") === "https://x.test/a.jpg",
    );
    expect(safe).toHaveLength(1);
    expect(safe[0].getAttribute("rel")).toBe("noopener noreferrer");
    const unsafe = Array.from(container.querySelectorAll("a")).filter((a) =>
      (a.getAttribute("href") ?? "").toLowerCase().startsWith("javascript:"),
    );
    expect(unsafe).toHaveLength(0);
    expect(container.textContent).toContain("javascript:alert(1)");
  });

  it("renders dispute text as text, not markup (Admin disputes: Row detail and unsafe evidence URL)", () => {
    const { container } = render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[dispute({ reason: "<img src=x onerror=alert(1)>" })]}
      />,
    );
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
    expect(container.querySelectorAll("img")).toHaveLength(0);
  });

  it("offers only OPEN transitions on an open dispute (Admin disputes: Start investigating)", () => {
    render(<DisputeCasesPanel canDecide {...base} />);
    expect(
      screen.getByRole("button", { name: "Bắt đầu điều tra" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Từ chối" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Giải quyết" })).toBeNull();
  });

  it("shows the dispute detail with its new status after an action (Admin disputes: Start investigating)", async () => {
    vi.mocked(resolveDisputeAction).mockResolvedValue({
      ok: true,
      data: investigating(),
    });
    render(<DisputeCasesPanel canDecide {...base} />);
    fireEvent.click(screen.getByRole("button", { name: "Bắt đầu điều tra" }));
    await waitFor(() =>
      expect(nav.push).toHaveBeenCalledWith("/admin/disputes?dispute=d-1"),
    );
    expect(resolveDisputeAction).toHaveBeenCalledTimes(1);
    expect(resolveDisputeAction).toHaveBeenCalledWith(
      expect.objectContaining({ disputeId: "d-1", status: "INVESTIGATING" }),
    );
  });

  it("offers note, resolve and reject on an investigating dispute (Admin disputes: Start investigating)", () => {
    render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[]}
        detail={investigating()}
        status="open"
      />,
    );
    expect(
      screen.getByRole("button", { name: "Cập nhật ghi chú" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Giải quyết" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Từ chối" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Bắt đầu điều tra" }),
    ).toBeNull();
    expect(screen.getByText("Đang điều tra")).toBeInTheDocument();
  });

  it("offers no action on a closed dispute (Admin disputes: Start investigating)", () => {
    render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[
          dispute({
            id: "d-r",
            status: "RESOLVED",
          }),
          dispute({ id: "d-j", status: "REJECTED" }),
        ]}
        status="resolved"
      />,
    );
    for (const name of [
      "Bắt đầu điều tra",
      "Cập nhật ghi chú",
      "Giải quyết",
      "Từ chối",
    ]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
  });

  it("requires a ruling (Admin disputes: Ruling is required)", () => {
    opened();
    click("Giải quyết");
    expect(screen.getByText("Vui lòng chọn phán quyết.")).toBeInTheDocument();
    expect(resolveDisputeAction).not.toHaveBeenCalled();
    expect(nav.push).not.toHaveBeenCalled();
  });

  it("confirms a buyer-favour ruling with its amount before sending (Admin disputes: Buyer-favour needs confirmation)", async () => {
    resolved();
    opened();
    type("Ghi chú xử lý", "Hoàn tiền cho người mua");
    pickRuling("BUYER_FAVOUR");
    expect(screen.getByLabelText(AMOUNT)).toHaveValue("200000");
    expect(
      screen.getByText("Gồm tiền và xu, nhiều nhất 200.000đ."),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Người mua đọc được ghi chú này."),
    ).toBeInTheDocument();
    click("Giải quyết");
    const text = confirmText("200.000đ") + WHOLE;
    expect(screen.getByText(text)).toBeInTheDocument();
    expect(resolveDisputeAction).not.toHaveBeenCalled();

    click("Hủy");
    expect(screen.queryByText(text)).toBeNull();
    expect(resolveDisputeAction).not.toHaveBeenCalled();

    click("Giải quyết");
    click("Xác nhận");
    await waitFor(() => expect(resolveDisputeAction).toHaveBeenCalledTimes(1));
    expect(resolveDisputeAction).toHaveBeenCalledWith({
      disputeId: "d-1",
      status: "RESOLVED",
      resolution: "Hoàn tiền cho người mua",
      ruling: "BUYER_FAVOUR",
      awardedValue: 200000,
    });
    await waitFor(() =>
      expect(nav.push).toHaveBeenCalledWith("/admin/disputes?dispute=d-1"),
    );
  });

  it("sends the awarded part and refuses an amount outside the limit (Admin disputes: Dispute award: A part is awarded)", async () => {
    resolved();
    opened();
    pickRuling("BUYER_FAVOUR");
    for (const value of ["0", "200001", "1,5", ""]) {
      type(AMOUNT, value);
      click("Giải quyết");
      expect(
        screen.getByText("Số tiền phải từ 1đ đến 200.000đ."),
      ).toBeInTheDocument();
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.getByLabelText(AMOUNT)).toHaveValue(value);
    }
    expect(resolveDisputeAction).not.toHaveBeenCalled();
    type(AMOUNT, "120000");
    click("Giải quyết");
    expect(screen.getByText(confirmText("120.000đ"))).toBeInTheDocument();
    click("Xác nhận");
    await waitFor(() =>
      expect(resolveDisputeAction).toHaveBeenCalledWith(
        expect.objectContaining({ awardedValue: 120000 }),
      ),
    );
  });

  it("shows a fixed award as text (Admin disputes: Dispute award: Cash that is decided is ruled as a whole)", async () => {
    resolved();
    opened({ awardLimit: 75290, awardFixed: true });
    pickRuling("BUYER_FAVOUR");
    expect(screen.queryByLabelText(AMOUNT)).toBeNull();
    expect(screen.getByText(`${AMOUNT}: 75.290đ`)).toBeInTheDocument();
    click("Giải quyết");
    expect(screen.getByText(confirmText("75.290đ"))).toBeInTheDocument();
    click("Xác nhận");
    await waitFor(() =>
      expect(resolveDisputeAction).toHaveBeenCalledWith(
        expect.objectContaining({ awardedValue: 75290 }),
      ),
    );
  });

  it("offers only the end of a case that is settled (Admin disputes: Dispute detail: The buyer confirmed the cash meanwhile)", async () => {
    resolved();
    for (const status of ["OPEN", "INVESTIGATING"] as const) {
      opened({ status }, true);
      expect(screen.getByText(SETTLED)).toBeInTheDocument();
      expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
        "Từ chối",
      ]);
      expect(screen.queryByLabelText("Phán quyết")).toBeNull();
      expect(screen.queryByLabelText(AMOUNT)).toBeNull();
      if (status === "OPEN") cleanup();
    }
    type("Ghi chú xử lý", "Đã nhận tiền");
    click("Từ chối");
    expect(screen.getByRole("dialog", { description: REFUSE })).toBeVisible();
    expect(resolveDisputeAction).not.toHaveBeenCalled();
    click("Xác nhận");
    await waitFor(() => expect(resolveDisputeAction).toHaveBeenCalledTimes(1));
    expect(resolveDisputeAction).toHaveBeenCalledWith({
      disputeId: "d-1",
      status: "REJECTED",
      resolution: "Đã nhận tiền",
      awardedValue: 0,
    });
  });

  it("asks before refusing, from the list and from the detail (Admin disputes: Dispute decision: A refusal asks first)", async () => {
    resolved();
    for (const draw of [
      () => render(<DisputeCasesPanel canDecide {...base} />),
      () => opened(),
    ]) {
      vi.clearAllMocks();
      draw();
      type("Ghi chú xử lý", "Không đủ bằng chứng");
      const refuse = screen.getByRole("button", { name: "Từ chối" });
      refuse.focus();
      fireEvent.click(refuse);
      const dialog = screen.getByRole("dialog", { description: REFUSE });
      expect(dialog).toContainElement(document.activeElement as HTMLElement);
      expect(resolveDisputeAction).not.toHaveBeenCalled();
      click("Hủy");
      expect(screen.queryByRole("dialog")).toBeNull();
      await waitFor(() => expect(refuse).toHaveFocus());
      expect(resolveDisputeAction).not.toHaveBeenCalled();
      fireEvent.click(refuse);
      click("Xác nhận");
      await waitFor(() =>
        expect(resolveDisputeAction).toHaveBeenCalledTimes(1),
      );
      expect(resolveDisputeAction).toHaveBeenCalledWith({
        disputeId: "d-1",
        status: "REJECTED",
        resolution: "Không đủ bằng chứng",
        awardedValue: 0,
      });
      await waitFor(() => expect(nav.push).toHaveBeenCalledTimes(1));
      cleanup();
    }
  });

  it("asks before ruling for the seller (Admin disputes: Dispute decision: A ruling for the seller asks first)", async () => {
    resolved();
    opened();
    pickRuling("SELLER_FAVOUR");
    const resolve = screen.getByRole("button", { name: "Giải quyết" });
    resolve.focus();
    fireEvent.click(resolve);
    expect(
      screen.getByRole("dialog", { description: SELLER_WINS }),
    ).toContainElement(document.activeElement as HTMLElement);
    click("Hủy");
    await waitFor(() => expect(resolve).toHaveFocus());
    expect(resolveDisputeAction).not.toHaveBeenCalled();
    fireEvent.click(resolve);
    click("Xác nhận");
    await waitFor(() => expect(resolveDisputeAction).toHaveBeenCalledTimes(1));
    expect(resolveDisputeAction).toHaveBeenCalledWith({
      disputeId: "d-1",
      status: "RESOLVED",
      resolution: "",
      ruling: "SELLER_FAVOUR",
      awardedValue: 0,
    });
  });

  it("closes an open confirmation when the ruling, note or amount changes (Admin disputes: Dispute decision: A change closes the confirmation)", () => {
    opened();
    const changes: [string, string, () => void][] = [
      ["BUYER_FAVOUR", "Giải quyết", () => type(AMOUNT, "1000")],
      ["BUYER_FAVOUR", "Giải quyết", () => pickRuling("SELLER_FAVOUR")],
      ["SELLER_FAVOUR", "Giải quyết", () => type("Ghi chú xử lý", "a")],
      ["SELLER_FAVOUR", "Từ chối", () => type("Ghi chú xử lý", "b")],
      ["SELLER_FAVOUR", "Từ chối", () => pickRuling("BUYER_FAVOUR")],
    ];
    for (const [ruling, button, change] of changes) {
      pickRuling(ruling);
      click(button);
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      expect(screen.queryByRole("textbox")).toBeNull();
      expect(screen.queryByRole("combobox")).toBeNull();
      click("Hủy");
      change();
      expect(screen.queryByRole("dialog")).toBeNull();
    }
    pickRuling("");
    click("Từ chối");
    click("Hủy");
    click("Giải quyết");
    expect(screen.getByText("Vui lòng chọn phán quyết.")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(resolveDisputeAction).not.toHaveBeenCalled();
  });

  it("updates the note without a confirmation and drops an open one (Admin disputes: Dispute decision: Investigating and the note do not ask)", async () => {
    resolved();
    opened();
    click("Từ chối");
    expect(
      screen.queryByRole("button", { name: "Cập nhật ghi chú" }),
    ).toBeNull();
    click("Hủy");
    click("Cập nhật ghi chú");
    expect(screen.queryByRole("dialog")).toBeNull();
    await waitFor(() => expect(resolveDisputeAction).toHaveBeenCalledTimes(1));
    expect(resolveDisputeAction).toHaveBeenCalledWith(
      expect.objectContaining({ status: "INVESTIGATING" }),
    );
  });

  it("opens the dispute to rule on it (Admin disputes: Dispute detail: A ruling is given below the card)", () => {
    render(
      <DisputeCasesPanel canDecide {...base} disputes={[investigating()]} />,
    );
    expect(screen.getByRole("link", { name: "Giải quyết" })).toHaveAttribute(
      "href",
      "/admin/disputes?dispute=d-1",
    );
    expect(screen.queryByRole("button", { name: "Giải quyết" })).toBeNull();
    expect(screen.queryByLabelText("Phán quyết")).toBeNull();
    expect(screen.queryByLabelText(AMOUNT)).toBeNull();
    expect(resolveDisputeAction).not.toHaveBeenCalled();
  });

  it("shows how long an open dispute has waited (Admin disputes: Dispute age: An old case is seen in the list)", () => {
    render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[
          dispute({ id: "a", createdAt: "2026-10-20T00:00:00.000Z" }),
          investigating({ id: "b", createdAt: "2026-10-25T21:00:00.000Z" }),
          dispute({ id: "c", status: "REJECTED" }),
        ]}
      />,
    );
    expect(screen.getAllByText(/^Chờ \d/).map((e) => e.textContent)).toEqual([
      "Chờ 6 ngày",
      "Chờ 3 giờ",
    ]);
  });

  it("shows an action error and keeps the status (Admin disputes: Server refuses the transition; Audit service is down)", async () => {
    render(<DisputeCasesPanel canDecide {...base} />);
    for (const error of [
      "Không thể chuyển khiếu nại sang trạng thái này.",
      "Hệ thống kiểm toán tạm thời không khả dụng. Chưa có thay đổi nào được lưu.",
    ]) {
      vi.mocked(resolveDisputeAction).mockResolvedValueOnce({
        ok: false,
        error,
      });
      fireEvent.click(screen.getByRole("button", { name: "Bắt đầu điều tra" }));
      await waitFor(() => expect(screen.getByText(error)).toBeInTheDocument());
      expect(nav.push).not.toHaveBeenCalled();
      expect(screen.getAllByText("Đang chờ xử lý")).toHaveLength(2);
      expect(
        screen.getByRole("button", { name: "Bắt đầu điều tra" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Từ chối" }),
      ).toBeInTheDocument();
    }
  });

  it("is single-flight (Admin disputes: Double click on a resolve sends one request)", async () => {
    let release: (v: Awaited<ReturnType<typeof resolveDisputeAction>>) => void =
      () => {};
    vi.mocked(resolveDisputeAction).mockReturnValue(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    opened();
    pickRuling("BUYER_FAVOUR");
    click("Giải quyết");
    const confirm = screen.getByRole("button", { name: "Xác nhận" });
    fireEvent.click(confirm);
    fireEvent.click(confirm);
    expect(resolveDisputeAction).toHaveBeenCalledTimes(1);
    release({ ok: true, data: dispute({ status: "RESOLVED" }) });
    await waitFor(() => expect(nav.push).toHaveBeenCalledTimes(1));
    expect(resolveDisputeAction).toHaveBeenCalledTimes(1);
  });
});

describe("DisputeCasesPanel accessibility", () => {
  it("the list, the opened dispute with its card and the confirmation have no axe violations", async () => {
    render(
      <DisputeCasesPanel
        canDecide
        {...base}
        disputes={[investigating(), investigating({ id: "d-2" })]}
        nextCursor="c1"
        status="investigating"
        detail={investigating({ id: "d-3", awardLimit: 200000 })}
        card={<section aria-label="Hoàn và trả">Thẻ</section>}
      />,
    );
    expect(await violations(document.body)).toEqual([]);
    pickRuling("BUYER_FAVOUR");
    click("Giải quyết");
    expect(
      screen.getByText(confirmText("200.000đ") + WHOLE),
    ).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
    click("Hủy");
    fireEvent.click(screen.getAllByRole("button", { name: "Từ chối" })[0]);
    expect(
      screen.getByRole("dialog", { description: REFUSE }),
    ).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });
});
