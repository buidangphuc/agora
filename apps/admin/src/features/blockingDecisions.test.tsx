import { HideReviewReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { ReviewRejectReason } from "@fe-platform/contract/platform/eval/v1/eval_pb";
import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { ShopSuspensionReason } from "@fe-platform/contract/platform/shop/v1/shop_pb";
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

import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

const actions = vi.hoisted(() => ({
  setUserStatusAction: vi.fn(),
  setShopSuspensionAction: vi.fn(),
  hideReviewAction: vi.fn(),
  unhideReviewAction: vi.fn(),
  resolveReviewItemAction: vi.fn(),
  moderateListingAction: vi.fn(),
  viewKycDocumentAction: vi.fn(),
  reviewKycAction: vi.fn(),
  resolveCodFlagAction: vi.fn(),
  handOverOrderAction: vi.fn(),
  forceCancelAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("@/features/admin/userActions", () => actions);
vi.mock("@/features/shops/actions", () => actions);
vi.mock("@/features/admin/reviewActions", () => actions);
vi.mock("@/features/admin/reviewItemActions", () => actions);
vi.mock("@/features/admin/moderationActions", () => actions);
vi.mock("@/features/admin/kycActions", () => actions);
vi.mock("@/features/admin/codFlagActions", () => actions);
vi.mock("@/features/orders/actions", () => actions);

import { CodFlagRowControls } from "@/features/admin/CodFlagRowControls";
import { DisputeCasesPanel } from "@/features/admin/DisputeCasesPanel";
import { KycQueueView } from "@/features/admin/KycQueueView";
import { ModerationQueueView } from "@/features/admin/ModerationQueueView";
import { ReviewItemControls } from "@/features/admin/ReviewItemControls";
import { ReviewVisibilityControl } from "@/features/admin/ReviewVisibilityControl";
import { Users } from "@/features/admin/Users";
import { OrderControls } from "@/features/orders/OrderControls";
import { ShopRowControls } from "@/features/shops/ShopRowControls";

beforeEach(() => {
  vi.clearAllMocks();
  for (const action of Object.values(actions)) {
    action.mockResolvedValue({ ok: true, message: "xong", data: {} });
  }
});
afterEach(cleanup);

const shown = (ui: React.ReactElement) =>
  render(<ToastProvider>{ui}</ToastProvider>);
const click = (name: string, scope?: HTMLElement) =>
  fireEvent.click(
    (scope ? within(scope) : screen).getByRole("button", { name }),
  );
const pick = (label: string | RegExp, value: string | number) =>
  fireEvent.change(within(screen.getByRole("dialog")).getByLabelText(label), {
    target: { value: String(value) },
  });

describe("blocking decisions", () => {
  it("names the user and the new status before a ban is sent, and keeps the form on a refusal", async () => {
    actions.setUserStatusAction.mockResolvedValue({
      ok: false,
      error: "Không thể cấm.",
    });
    shown(
      <Users
        users={[
          {
            id: "u-9",
            displayName: "Bình",
            loginHint: "",
            roles: ["buyer"],
            status: "active",
            statusReason: UserStatusReason.UNSPECIFIED,
            statusUntil: "",
          },
        ]}
        nextCursor=""
        filters={{ query: "", status: undefined, cursor: "" }}
        selfId="a1"
        canSetStatus
        canLinkStaff={false}
      />,
    );
    click("Đổi trạng thái");
    fireEvent.change(screen.getByLabelText("Trạng thái mới"), {
      target: { value: "banned" },
    });
    fireEvent.change(screen.getByLabelText("Mã lý do"), {
      target: { value: String(UserStatusReason.FRAUD) },
    });
    fireEvent.change(screen.getByLabelText("Ghi chú (tối đa 500 ký tự)"), {
      target: { value: "nhiều đơn giả" },
    });
    click("Cập nhật trạng thái");
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Bình");
    expect(dialog).toHaveTextContent("Cấm");
    expect(actions.setUserStatusAction).not.toHaveBeenCalled();

    click("Xác nhận", dialog);
    await waitFor(() => expect(dialog).toHaveTextContent("Không thể cấm."));
    expect(screen.getByLabelText("Ghi chú (tối đa 500 ký tự)")).toHaveValue(
      "nhiều đơn giả",
    );
    expect(screen.getByLabelText("Trạng thái mới")).toHaveValue("banned");
  });

  it("suspends a shop only with a reason code, and a note for Khác", async () => {
    shown(<ShopRowControls shopId="s1" name="Mộc" suspended={false} />);
    click("Tạm dừng");
    const confirm = within(screen.getByRole("dialog")).getByRole("button", {
      name: "Tạm dừng",
    });
    expect(confirm).toBeDisabled();
    pick(/Lý do/, ShopSuspensionReason.OTHER);
    expect(confirm).toBeDisabled();
    pick(/Ghi chú/, "bán sai ngành");
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(actions.setShopSuspensionAction).toHaveBeenCalledWith(
        "s1",
        true,
        ShopSuspensionReason.OTHER,
        "bán sai ngành",
      ),
    );
  });

  it("hides a review with a reason code", async () => {
    shown(<ReviewVisibilityControl reviewId="r1" hidden={false} />);
    click("Ẩn");
    const confirm = within(screen.getByRole("dialog")).getByRole("button", {
      name: "Ẩn đánh giá",
    });
    expect(confirm).toBeDisabled();
    pick(/Lý do ẩn/, HideReviewReason.SPAM);
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(actions.hideReviewAction).toHaveBeenCalledWith(
        "r1",
        HideReviewReason.SPAM,
        "",
      ),
    );
  });

  it("rejects an AI answer with a reason code", async () => {
    shown(
      <ReviewItemControls
        item={{
          itemId: "i1",
          question: "q",
          answer: "a",
          cards: [],
          createdAt: "",
        }}
        onResolved={() => {}}
      />,
    );
    click("Từ chối");
    const confirm = within(screen.getByRole("dialog")).getByRole("button", {
      name: "Từ chối câu trả lời",
    });
    expect(confirm).toBeDisabled();
    pick(/Lý do/, ReviewRejectReason.UNSAFE);
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(actions.resolveReviewItemAction).toHaveBeenCalledWith(
        "i1",
        "fail",
        ReviewRejectReason.UNSAFE,
        "",
      ),
    );
  });

  it("asks before a COD flag is closed and before an order is handed over", async () => {
    shown(<CodFlagRowControls flagId="f1" />);
    click("Đã xử lý");
    expect(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Xác nhận",
      }),
    ).toBeDisabled();
    cleanup();

    shown(
      <OrderControls orderId="o1" canShip canCancel={false} shipped={false} />,
    );
    click("Bàn giao vận chuyển");
    expect(actions.handOverOrderAction).not.toHaveBeenCalled();
    click("Xác nhận bàn giao", screen.getByRole("dialog"));
    await waitFor(() =>
      expect(actions.handOverOrderAction).toHaveBeenCalledWith("o1"),
    );
  });
});

const submission: KycSubmissionView = {
  id: "k1",
  userId: "u1",
  documentType: 1,
  status: "PENDING",
  documentCount: 2,
  rejectReason: 0,
  createdAt: "2026-12-01T00:00:00Z",
  reviewedAt: "",
};

describe("case facts", () => {
  it("shows identity documents on the page and approves only after all were opened", async () => {
    actions.viewKycDocumentAction.mockImplementation(async (fd: FormData) => ({
      ok: true,
      url: `https://files.test/doc-${fd.get("index")}`,
      expiresAt: "2099-12-01T00:05:00Z",
    }));
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => ({
        ok: true,
        blob: async () =>
          new Blob(["x"], {
            type: url.endsWith("1") ? "application/pdf" : "image/jpeg",
          }),
      })),
    );
    URL.createObjectURL = vi.fn(() => "blob:doc");
    URL.revokeObjectURL = vi.fn();
    shown(
      <KycQueueView
        items={[submission]}
        nextCursor=""
        status="PENDING"
        canOpen
        canDecide
      />,
    );
    const approve = screen.getByRole("button", { name: "Duyệt" });
    expect(approve).toBeDisabled();
    click("Xem tài liệu 1");
    fireEvent.load(await screen.findByRole("img", { name: "Tài liệu 1" }));
    expect(approve).toBeDisabled();
    click("Xem tài liệu 2");
    fireEvent.load(await screen.findByTitle("Tài liệu 2"));
    expect(approve).toBeEnabled();
    fireEvent.click(approve);
    expect(actions.reviewKycAction).not.toHaveBeenCalled();
    click("Xác nhận duyệt", screen.getByRole("dialog"));
    await waitFor(() => expect(actions.reviewKycAction).toHaveBeenCalled());
  });

  it("lets a member who may not open documents approve as before", async () => {
    shown(
      <KycQueueView
        items={[submission]}
        nextCursor=""
        status="PENDING"
        canOpen={false}
        canDecide
      />,
    );
    expect(screen.queryByRole("button", { name: /Xem tài liệu/ })).toBeNull();
    expect(screen.queryByText(/trước khi duyệt/)).toBeNull();
    click("Duyệt");
    click("Xác nhận duyệt", screen.getByRole("dialog"));
    await waitFor(() => expect(actions.reviewKycAction).toHaveBeenCalled());
  });

  it("shows pictures, description and a link on a listing to moderate, and asks before approving", async () => {
    shown(
      <ModerationQueueView
        items={[
          {
            id: "l1",
            title: "Ghế gỗ",
            description: "Gỗ sồi đã qua sử dụng",
            imageUrls: ["https://media.test/a.jpg"],
            sellerId: "s1",
            price: 1000,
            submittedAt: "",
            screenFlags: [],
          },
        ]}
        nextCursor=""
        basePath="/admin/listings"
        canDecide
      />,
    );
    expect(screen.getByText("Gỗ sồi đã qua sử dụng")).toBeInTheDocument();
    expect(
      screen.getByRole("img", { name: "Ảnh 1 của Ghế gỗ" }),
    ).toHaveAttribute("src", "https://media.test/a.jpg");
    expect(screen.getByRole("link", { name: "Ghế gỗ" })).toHaveAttribute(
      "href",
      "/admin/listings/l1",
    );
    click("Duyệt");
    expect(actions.moderateListingAction).not.toHaveBeenCalled();
    click("Xác nhận duyệt", screen.getByRole("dialog"));
    await waitFor(() =>
      expect(actions.moderateListingAction).toHaveBeenCalledWith(
        "l1",
        "approve",
        0,
        "",
      ),
    );
  });

  it("shows the evidence of a dispute as pictures", () => {
    shown(
      <DisputeCasesPanel
        disputes={[
          {
            id: "d1",
            orderId: "o1",
            claimantId: "b1",
            defendantId: "s1",
            reason: "hỏng",
            resolution: "",
            status: "OPEN",
            ruling: "",
            createdAt: "2026-12-01T00:00:00Z",
            awardLimit: 0,
            awardFixed: false,
            evidenceUrls: ["evidence/b1/x"],
            evidenceLinks: ["https://files.test/x?sig=1"],
          } as never,
        ]}
        nextCursor=""
        status="open"
        canDecide={false}
        now={Date.parse("2026-12-02T00:00:00Z")}
      />,
    );
    expect(
      screen.getByRole("img", { name: "Ảnh bằng chứng 1" }),
    ).toHaveAttribute("src", "https://files.test/x?sig=1");
    expect(screen.queryByText("evidence/b1/x")).toBeNull();
  });
});

it("removes a picture of the evidence on the staff page when its link has ended", () => {
  vi.useFakeTimers();
  shown(
    <DisputeCasesPanel
      disputes={[
        {
          id: "d1",
          orderId: "o1",
          claimantId: "b1",
          defendantId: "s1",
          reason: "hỏng",
          resolution: "",
          status: "OPEN",
          ruling: "",
          createdAt: "2026-12-01T00:00:00Z",
          awardLimit: 0,
          awardFixed: false,
          evidenceUrls: ["evidence/b1/x"],
          evidenceLinks: ["https://files.test/x?X-Amz-Expires=300"],
        } as never,
      ]}
      nextCursor=""
      status="open"
      canDecide={false}
      now={Date.parse("2026-12-02T00:00:00Z")}
    />,
  );
  expect(
    screen.getByRole("img", { name: "Ảnh bằng chứng 1" }),
  ).toBeInTheDocument();
  act(() => vi.advanceTimersByTime(300_000));
  expect(screen.queryByRole("img", { name: "Ảnh bằng chứng 1" })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Ảnh đã hết hạn xem. Tải lại" }),
  ).toBeInTheDocument();
  vi.useRealTimers();
});
