import {
  KycDocumentType,
  KycRejectReason,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { KycQueueView } from "./KycQueueView";
import { reviewKycAction, viewKycDocumentAction } from "./kycActions";

// Contract under test (implementer creates src/features/admin/KycQueueView.tsx):
//   <KycQueueView items nextCursor status />
//   items: KycSubmissionView[] (id, userId, documentType, status, documentCount,
//   rejectReason, createdAt ISO, reviewedAt) rendered in the given order as table
//   rows (role "row" after the header). createdAt shown as YYYY-MM-DD HH:mm:ss
//   UTC+07:00. status: current filter "PENDING"|"VERIFIED"|"REJECTED".
//   Empty list -> "Không có hồ sơ nào đang chờ duyệt.". nextCursor "" -> no
//   "Trang sau" link, else link whose href has tab=kyc and cursor=<c>.
//   Per row: buttons "Xem tài liệu N" for N=1..documentCount; click calls
//   viewKycDocumentAction(formData{submissionId,index=N-1}); success reveals link
//   "Mở tài liệu" (target _blank, rel "noopener noreferrer") and the expiry;
//   failure shows the error in an alert. "Duyệt" (reviewKycAction approve) and
//   "Từ chối" (opens KycRejectDialog) only on PENDING rows.

vi.mock("./kycActions", () => ({
  reviewKycAction: vi.fn(),
  viewKycDocumentAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));

const stored = (type = "image/jpeg", ok = true) =>
  vi.fn(async () => ({ ok, blob: async () => new Blob(["x"], { type }) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal("fetch", stored());
  URL.createObjectURL = vi.fn(() => "blob:doc");
  URL.revokeObjectURL = vi.fn();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const row = (over: Record<string, unknown> = {}) => ({
  id: "k-1",
  userId: "u-seller-1",
  documentType: KycDocumentType.NATIONAL_ID,
  status: "PENDING" as const,
  documentCount: 2,
  rejectReason: KycRejectReason.UNSPECIFIED,
  createdAt: "2026-10-05T17:00:00.000Z",
  reviewedAt: "",
  ...over,
});

const view = (items: ReturnType<typeof row>[], extra = {}) =>
  render(
    <KycQueueView
      items={items}
      nextCursor=""
      status="PENDING"
      canOpen
      canDecide
      {...extra}
    />,
  );

async function openAllDocuments(
  scope: Pick<typeof screen, "getAllByRole"> = screen,
) {
  vi.mocked(viewKycDocumentAction).mockResolvedValue({
    ok: true,
    url: "https://files.test/doc",
    expiresAt: "2099-12-01T00:05:00Z",
  });
  const buttons = scope.getAllByRole("button", { name: /Xem tài liệu/ });
  for (const [i, button] of buttons.entries()) {
    fireEvent.click(button);
    fireEvent.load(
      await screen.findByRole("img", { name: `Tài liệu ${i + 1}` }),
    );
    await waitFor(() => expect(button).not.toBeDisabled());
  }
}

describe("KycQueueView", () => {
  it("draws files and decisions only with their permission", () => {
    const only = view([row()], { canOpen: false, canDecide: false });
    expect(screen.queryByRole("button", { name: /Xem tài liệu/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Từ chối" })).toBeNull();
    expect(screen.queryByRole("columnheader", { name: "Thao tác" })).toBeNull();
    expect(screen.getByText("2 tài liệu")).toBeInTheDocument();
    only.unmount();

    view([row()], { canOpen: false });
    expect(screen.queryByRole("button", { name: /Xem tài liệu/ })).toBeNull();
    expect(screen.getByRole("button", { name: "Duyệt" })).toBeInTheDocument();
  });

  it("puts the documents before the time and the status", () => {
    view([row()]);
    expect(
      screen.getAllByRole("columnheader").map((head) => head.textContent),
    ).toEqual([
      "Mã hồ sơ",
      "Người bán",
      "Loại giấy tờ",
      "Tài liệu",
      "Gửi lúc",
      "Trạng thái",
      "Thao tác",
    ]);
  });

  it("renders rows in the given order with user id, count and UTC+07:00 time (KYC queue: Pending submissions are listed oldest first)", () => {
    view([
      row({ id: "k-1", userId: "u-a", createdAt: "2026-10-05T17:00:00.000Z" }),
      row({ id: "k-2", userId: "u-b", createdAt: "2026-10-06T01:00:00.000Z" }),
      row({ id: "k-3", userId: "u-c", createdAt: "2026-10-07T01:00:00.000Z" }),
    ]);
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows).toHaveLength(3);
    expect(rows[0].textContent).toContain("u-a");
    expect(rows[1].textContent).toContain("u-b");
    expect(rows[2].textContent).toContain("u-c");
    expect(rows[0].textContent).toContain("2026-10-06 00:00:00");
    expect(rows[1].textContent).toContain("2026-10-06 08:00:00");
    expect(rows[0].textContent).toContain("k-1");
  });

  it("shows a Trang sau link with the cursor only when there is a next page (KYC queue: Page boundary at 20 rows)", () => {
    const items = Array.from({ length: 20 }, (_, i) =>
      row({ id: `k-${i}`, userId: `u-${i}` }),
    );
    const { unmount } = view(items, { nextCursor: "cur-20" });
    expect(screen.getAllByRole("row").slice(1)).toHaveLength(20);
    const next = screen.getByRole("link", { name: "Trang sau" });
    expect(next.getAttribute("href")).toContain("/admin/kyc?");
    expect(next.getAttribute("href")).toContain("cursor=cur-20");
    unmount();
    view([row()], { nextCursor: "" });
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("shows the empty message and no rows (KYC queue: Empty queue)", () => {
    view([]);
    expect(
      screen.getByText("Không có hồ sơ nào đang chờ duyệt."),
    ).toBeInTheDocument();
    expect(screen.queryAllByRole("row").length).toBeLessThanOrEqual(1);
    expect(screen.queryByRole("button", { name: /Xem tài liệu/ })).toBeNull();
  });

  it("shows decided rows with status, reason code and no action buttons (KYC queue: Decided submissions are reachable through the filter)", () => {
    view(
      [
        row({
          status: "REJECTED",
          rejectReason: KycRejectReason.DOCUMENT_UNREADABLE,
          reviewedAt: "2026-10-06T00:00:00.000Z",
        }),
      ],
      { status: "REJECTED" },
    );
    expect(screen.getAllByText("Bị từ chối")).toHaveLength(2);
    expect(screen.getByText("Giấy tờ không đọc được")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Duyệt" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Từ chối" })).toBeNull();
  });

  it("shows exactly documentCount view buttons (KYC queue: Document button count matches the document count)", () => {
    view([row({ documentCount: 3 })]);
    const btns = screen.getAllByRole("button", { name: /^Xem tài liệu \d+$/ });
    expect(btns.map((b) => b.textContent)).toEqual([
      "Xem tài liệu 1",
      "Xem tài liệu 2",
      "Xem tài liệu 3",
    ]);
    expect(screen.queryByRole("button", { name: "Xem tài liệu 4" })).toBeNull();
  });

  it("contains no link or URL before any click (KYC queue: No document URL is present before the click)", () => {
    const { container } = view([row()]);
    expect(screen.queryByRole("link", { name: "Mở tài liệu" })).toBeNull();
    expect(container.innerHTML).not.toMatch(/https?:\/\//);
    expect(viewKycDocumentAction).not.toHaveBeenCalled();
  });

  it("reveals the link with expiry after a successful view and calls the action once with the zero-based index (KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry)", async () => {
    vi.mocked(viewKycDocumentAction).mockResolvedValue({
      ok: true,
      url: "https://files.example/kyc/doc-2?sig=abc",
      expiresAt: "2099-10-05T17:05:00.000Z",
    });
    view([row({ documentCount: 2 })]);
    fireEvent.click(screen.getByRole("button", { name: "Xem tài liệu 2" }));
    const link = await screen.findByRole("link", { name: "Mở tài liệu" });
    expect(link).toHaveAttribute(
      "href",
      "https://files.example/kyc/doc-2?sig=abc",
    );
    expect(link).toHaveAttribute("target", "_blank");
    expect(link.getAttribute("rel")).toContain("noopener");
    expect(link.getAttribute("rel")).toContain("noreferrer");
    expect(document.body.textContent).toContain("2099-10-06 00:05:00");
    expect(viewKycDocumentAction).toHaveBeenCalledTimes(1);
    const fd = vi.mocked(viewKycDocumentAction).mock.calls[0][0] as FormData;
    expect(fd.get("submissionId")).toBe("k-1");
    expect(fd.get("index")).toBe("1");
  });

  it("shows the refusal and no link when the view fails closed (KYC queue: Audit store down fails closed)", async () => {
    vi.mocked(viewKycDocumentAction).mockResolvedValue({
      ok: false,
      error:
        "Không ghi được nhật ký truy cập nên chưa mở được tài liệu. Vui lòng thử lại sau.",
    });
    view([row()]);
    fireEvent.click(screen.getByRole("button", { name: "Xem tài liệu 1" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không ghi được nhật ký truy cập nên chưa mở được tài liệu.",
    );
    expect(screen.queryByRole("link", { name: "Mở tài liệu" })).toBeNull();
  });

  it("offers Duyệt and Từ chối on pending rows and approves with the submission id (KYC queue: Approve removes the row and verifies the seller)", async () => {
    vi.mocked(reviewKycAction).mockResolvedValue({
      ok: true,
      message: "Đã duyệt hồ sơ xác minh.",
    });
    view([row()]);
    expect(screen.getByRole("button", { name: "Từ chối" })).toBeInTheDocument();
    await openAllDocuments();
    fireEvent.click(screen.getByRole("button", { name: "Duyệt" }));
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận duyệt" }));
    await waitFor(() => expect(reviewKycAction).toHaveBeenCalledTimes(1));
    const fd = vi.mocked(reviewKycAction).mock.calls[0][0] as FormData;
    expect(fd.get("submissionId")).toBe("k-1");
    expect(fd.get("decision")).toBe("approve");
  });

  it("opens the reject dialog that blocks an empty reason (KYC queue: Reject without a reason is blocked)", () => {
    view([row()]);
    fireEvent.click(screen.getByRole("button", { name: "Từ chối" }));
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: "Xác nhận" }),
    ).toBeDisabled();
    expect(reviewKycAction).not.toHaveBeenCalled();
  });
});

describe("KycQueueView with a document that changed after the submission", () => {
  const changed = {
    ok: false as const,
    error: "Tài liệu đã thay đổi hoặc bị xóa sau khi gửi.",
    documentChanged: true as const,
  };
  const rowOf = (user: string) =>
    within(screen.getByText(user).closest("tr") as HTMLElement);

  it.each([
    ["Xem tài liệu 1", viewKycDocumentAction],
    ["Duyệt", reviewKycAction],
  ])(
    "KYC queue: A replaced document leaves only the rejection - after %s",
    async (button, action) => {
      vi.mocked(action).mockResolvedValue(changed);
      view([
        row({ id: "k-1", userId: "u-a" }),
        row({ id: "k-2", userId: "u-b" }),
      ]);
      if (button === "Duyệt") {
        await openAllDocuments(rowOf("u-a"));
        await openAllDocuments(rowOf("u-b"));
        vi.mocked(viewKycDocumentAction).mockClear();
        fireEvent.click(rowOf("u-a").getByRole("button", { name: button }));
        fireEvent.click(screen.getByRole("button", { name: "Xác nhận duyệt" }));
      } else {
        fireEvent.click(rowOf("u-a").getByRole("button", { name: button }));
      }

      const alerts = await screen.findAllByRole("alert");
      expect(alerts.map((a) => a.textContent)).toEqual([
        `${changed.error} Chỉ có thể từ chối hồ sơ này.`,
      ]);
      expect(rowOf("u-a").getByRole("alert")).toBe(alerts[0]);
      expect(rowOf("u-a").queryByRole("button", { name: "Duyệt" })).toBeNull();
      expect(
        rowOf("u-a").queryByRole("link", { name: "Mở tài liệu" }),
      ).toBeNull();
      expect(
        rowOf("u-b").getByRole("button", { name: "Duyệt" }),
      ).toBeInTheDocument();
      expect(await violations(document.body)).toEqual([]);

      fireEvent.click(rowOf("u-a").getByRole("button", { name: "Từ chối" }));
      expect(screen.getByRole("dialog")).toBeInTheDocument();
    },
  );

  it("KYC queue: A replaced document leaves only the rejection - a decided row shows the change and offers no decision", async () => {
    vi.mocked(viewKycDocumentAction).mockResolvedValue(changed);
    view([row({ status: "VERIFIED" })], { status: "VERIFIED" });
    fireEvent.click(screen.getByRole("button", { name: "Xem tài liệu 1" }));
    expect((await screen.findByRole("alert")).textContent).toBe(changed.error);
    expect(screen.queryByRole("button", { name: "Từ chối" })).toBeNull();
  });
});

describe("KycQueueView documents", () => {
  const url = "https://files.test/doc";
  const open = (expiresAt = "2099-12-01T00:05:00Z") => {
    vi.mocked(viewKycDocumentAction).mockResolvedValue({
      ok: true,
      url,
      expiresAt,
    });
    view([row({ documentCount: 1 })]);
    fireEvent.click(screen.getByRole("button", { name: "Xem tài liệu 1" }));
  };
  const approve = () => screen.getByRole("button", { name: "Duyệt" });

  it("keeps approval closed when the picture cannot be drawn, and offers a retry", async () => {
    open();
    fireEvent.error(await screen.findByRole("img", { name: "Tài liệu 1" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không mở được tài liệu.",
    );
    expect(screen.queryByTitle("Tài liệu 1")).toBeNull();
    expect(approve()).toBeDisabled();
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xem tài liệu 1" }),
      ).toBeEnabled(),
    );
    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    await screen.findByRole("img", { name: "Tài liệu 1" });
    expect(viewKycDocumentAction).toHaveBeenCalledTimes(2);
  });

  it.each([
    ["refuses", stored("image/jpeg", false)],
    ["answers with an error page", stored("text/html")],
    [
      "is unreachable",
      vi.fn(async () => {
        throw new TypeError("network");
      }),
    ],
  ])("draws nothing when the store %s", async (_, fetched) => {
    vi.stubGlobal("fetch", fetched);
    open();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không mở được tài liệu.",
    );
    expect(screen.queryByRole("img", { name: "Tài liệu 1" })).toBeNull();
    expect(screen.queryByTitle("Tài liệu 1")).toBeNull();
    expect(approve()).toBeDisabled();
  });

  it("reads the file without the browser cache and frames a PDF", async () => {
    const fetched = stored("application/pdf");
    vi.stubGlobal("fetch", fetched);
    open();
    const frame = await screen.findByTitle("Tài liệu 1");
    expect(frame).toHaveAttribute("src", "blob:doc");
    fireEvent.load(frame);
    expect(approve()).toBeEnabled();
    expect(fetched).toHaveBeenCalledWith(
      url,
      expect.objectContaining({
        cache: "no-store",
        credentials: "omit",
        referrerPolicy: "no-referrer",
      }),
    );
  });

  it("takes the document off the page when its link expires", async () => {
    open(new Date(Date.now() + 200).toISOString());
    await screen.findByRole("img", { name: "Tài liệu 1" });
    await waitFor(() =>
      expect(screen.queryByRole("img", { name: "Tài liệu 1" })).toBeNull(),
    );
    expect(screen.queryByRole("link", { name: "Mở tài liệu" })).toBeNull();
    expect(screen.getByText(/Liên kết đã hết hạn/)).toBeInTheDocument();
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:doc");
  });
});

describe("KycQueueView accessibility", () => {
  it("the queue and the reject dialog without a reason have no axe violations", async () => {
    view([row(), row({ id: "k-2" })], { nextCursor: "c1" });
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(screen.getAllByRole("button", { name: "Từ chối" })[0]);
    expect(
      await screen.findByRole("button", { name: "Xác nhận" }),
    ).toBeDisabled();
    expect(await violations(document.body)).toEqual([]);
  });
});
