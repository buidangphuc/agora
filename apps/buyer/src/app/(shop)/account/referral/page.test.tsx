import { ReferralRewardReason } from "@fe-platform/contract/platform/referral/v1/referral_pb";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getMyReferral, listReferralRewards } from "@/lib/gateway/referral";
import { getPrincipal } from "@/lib/gateway/session";
import { listMyShareLinks } from "@/lib/gateway/sharing";
import { setupUser } from "@/test/user";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  notFound: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/referral", () => ({
  getMyReferral: vi.fn(),
  listReferralRewards: vi.fn(),
}));
vi.mock("@/lib/gateway/sharing", () => ({ listMyShareLinks: vi.fn() }));
vi.mock("@/features/account/referral/actions", () => ({
  deleteShareLinkAction: vi.fn(),
  redeemReferralAction: vi.fn(),
  createReferralInviteLinkAction: vi.fn(),
}));

import {
  createReferralInviteLinkAction,
  deleteShareLinkAction,
  redeemReferralAction,
} from "@/features/account/referral/actions";
import ReferralPage from "./page";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u", name: "t", scopes: [] });
  vi.mocked(getMyReferral).mockResolvedValue({
    code: "",
    invitedCount: 0,
    rewardsTotal: 0,
    pendingXu: 0,
    releasedXu: 0,
    redeemMaxAccountAgeSeconds: 604800,
  });
  vi.mocked(listReferralRewards).mockResolvedValue([]);
  vi.mocked(listMyShareLinks).mockResolvedValue({ links: [], nextCursor: "" });
});

describe("/account/referral", () => {
  it("links to the xu account", async () => {
    render(await ReferralPage({}));
    expect(
      screen.getByRole("link", { name: "Xem số dư và lịch sử xu" }),
    ).toHaveAttribute("href", "/account/xu");
  });

  it("S19 shows Empty when there are no rewards", async () => {
    render(await ReferralPage({}));
    expect(screen.getByText("Chưa có phần thưởng nào.")).toBeInTheDocument();
  });

  it("S17 shows statistics, the code with a copy button and a rewards timeline", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      code: "ABC123",
      invitedCount: 3,
      rewardsTotal: 150000,
      pendingXu: 0,
      releasedXu: 50000,
    });
    vi.mocked(listReferralRewards).mockResolvedValue([
      {
        id: "r1",
        amount: 50000,
        reason: ReferralRewardReason.INVITEE_FIRST_ORDER,
        createdAt: "01/10",
        status: "RELEASED",
        releaseAt: "",
      },
    ]);
    render(await ReferralPage({}));
    expect(screen.getByTestId("referral-code")).toHaveTextContent("ABC123");
    expect(screen.getByRole("button", { name: "Sao chép" })).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Tạo mã giới thiệu" }),
    ).toBeNull();
    expect(screen.getByText("Đã mời")).toBeInTheDocument();
    expect(screen.getByText("3")).toBeInTheDocument();
    const item = screen
      .getByText("Bạn bè hoàn tất đơn hàng đầu tiên")
      .closest("li");
    expect(item).not.toBeNull();
    expect(within(item as HTMLElement).getByText(/\+/)).toBeInTheDocument();
  });

  it("without a code shows the text and no button that creates one", async () => {
    render(await ReferralPage({}));
    expect(screen.getByText("Bạn chưa có mã giới thiệu.")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Tạo mã giới thiệu" }),
    ).toBeNull();
  });

  it("S23 an invalid redeem toasts and puts the server message on the field", async () => {
    const user = setupUser();
    vi.mocked(redeemReferralAction).mockResolvedValue({
      ok: false,
      error: "Mã giới thiệu không hợp lệ.",
    });
    render(await ReferralPage({}));
    const input = screen.getByLabelText("Mã của bạn bè");
    const submit = screen.getByRole("button", { name: "Nhập mã" });
    expect(submit).toBeDisabled();
    await user.type(input, "BAD");
    await user.click(submit);

    expect(redeemReferralAction).toHaveBeenCalledWith("BAD");
    expect(screen.getByText("Mã giới thiệu không hợp lệ.")).toBeInTheDocument();
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription("Mã giới thiệu không hợp lệ.");
  });

  it("S24 a valid redeem clears the field and toasts success", async () => {
    const user = setupUser();
    vi.mocked(redeemReferralAction).mockResolvedValue({ ok: true });
    render(await ReferralPage({}));
    const input = screen.getByLabelText("Mã của bạn bè");
    await user.type(input, "GOOD");
    await user.click(screen.getByRole("button", { name: "Nhập mã" }));
    expect(toast.success).toHaveBeenCalledWith("Đã ghi nhận mã giới thiệu.");
    expect(input).toHaveValue("");
  });
});

const baseReferral = {
  code: "ABC123",
  invitedCount: 2,
  rewardsTotal: 0,
  pendingXu: 0,
  releasedXu: 0,
};

describe("/account/referral invite link", () => {
  function stubClipboard() {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    });
    return writeText;
  }

  it("S1 copies <origin>/s/<shortCode> and toasts Đã sao chép link mời.", async () => {
    const writeText = stubClipboard();
    vi.mocked(getMyReferral).mockResolvedValue(baseReferral);
    vi.mocked(createReferralInviteLinkAction).mockResolvedValue({
      ok: true,
      data: { shortCode: "sh0rt" },
    });
    render(await ReferralPage({}));
    fireEvent.click(screen.getByRole("button", { name: "Chia sẻ link mời" }));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Đã sao chép link mời."),
    );
    expect(createReferralInviteLinkAction).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/s/sh0rt`);
  });

  it("S2 renders the invite button disabled and offers no generate-code when there is no code", async () => {
    render(await ReferralPage({}));
    const share = screen.getByRole("button", { name: "Chia sẻ link mời" });
    expect(share).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Tạo mã giới thiệu" }),
    ).toBeNull();
    fireEvent.click(share);
    expect(createReferralInviteLinkAction).not.toHaveBeenCalled();
  });

  it("S3 shows the error toast and leaves the clipboard unchanged on failure", async () => {
    const writeText = stubClipboard();
    vi.mocked(getMyReferral).mockResolvedValue(baseReferral);
    vi.mocked(createReferralInviteLinkAction).mockResolvedValue({
      ok: false,
      error: "Không tạo được link mời. Vui lòng thử lại.",
    });
    render(await ReferralPage({}));
    fireEvent.click(screen.getByRole("button", { name: "Chia sẻ link mời" }));
    await waitFor(() =>
      expect(
        screen.getByText("Không tạo được link mời. Vui lòng thử lại."),
      ).toBeInTheDocument(),
    );
    expect(writeText).not.toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalledWith("Đã sao chép link mời.");
  });

  it("S3 shows the same error toast when the action throws", async () => {
    const writeText = stubClipboard();
    vi.mocked(getMyReferral).mockResolvedValue(baseReferral);
    vi.mocked(createReferralInviteLinkAction).mockRejectedValue(
      new Error("boom"),
    );
    render(await ReferralPage({}));
    fireEvent.click(screen.getByRole("button", { name: "Chia sẻ link mời" }));
    await waitFor(() =>
      expect(
        screen.getByText("Không tạo được link mời. Vui lòng thử lại."),
      ).toBeInTheDocument(),
    );
    expect(writeText).not.toHaveBeenCalled();
  });

  it("S4 redirects a guest to login and renders no code, link or totals", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(ReferralPage({})).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Faccount%2Freferral",
    );
    expect(getMyReferral).not.toHaveBeenCalled();
    expect(listReferralRewards).not.toHaveBeenCalled();
  });
});

describe("/account/referral xu totals and statuses", () => {
  it("S17 renders pending and released totals in xu with no currency amount", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      ...baseReferral,
      pendingXu: 10000,
      releasedXu: 20000,
    });
    const { container } = render(await ReferralPage({}));
    expect(screen.getByText("Xu đang chờ")).toBeInTheDocument();
    expect(screen.getByText("Xu đã nhận")).toBeInTheDocument();
    expect(screen.getByText("10.000 xu")).toBeInTheDocument();
    expect(screen.getByText("20.000 xu")).toBeInTheDocument();
    expect(container.textContent ?? "").not.toMatch(/\d\s*[đ₫]/i);
  });

  it("S18 shows one status badge per listed reward with release date and no VOID row", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      ...baseReferral,
      pendingXu: 10000,
      releasedXu: 20000,
    });
    vi.mocked(listReferralRewards).mockResolvedValue([
      {
        id: "p",
        amount: 10000,
        reason: ReferralRewardReason.INVITEE_FIRST_ORDER,
        createdAt: "01/11",
        status: "PENDING",
        releaseAt: "20/11/2026",
      },
      {
        id: "r",
        amount: 20000,
        reason: ReferralRewardReason.UNSPECIFIED,
        createdAt: "02/11",
        status: "RELEASED",
        releaseAt: "",
      },
    ]);
    const { container } = render(await ReferralPage({}));

    const pending = screen
      .getByText("Bạn bè hoàn tất đơn hàng đầu tiên")
      .closest("li") as HTMLElement;
    expect(within(pending).getByText("Đang chờ")).toBeInTheDocument();
    expect(
      within(pending).getByText(/Dự kiến nhận: 20\/11\/2026/),
    ).toBeInTheDocument();

    const released = screen
      .getByText("Phần thưởng giới thiệu")
      .closest("li") as HTMLElement;
    expect(within(released).getByText("Đã nhận")).toBeInTheDocument();
    expect(within(released).queryByText(/Dự kiến nhận/)).toBeNull();

    expect(screen.getAllByText("Đang chờ")).toHaveLength(1);
    expect(screen.getAllByText("Đã nhận")).toHaveLength(1);
    expect(screen.queryByText("Đã hủy")).toBeNull();
    expect(container.querySelector("del, s, .line-through")).toBeNull();
    expect(within(pending).getByText(/10\.000 xu/)).toBeInTheDocument();
  });

  it("S26 shows a held reward as under review without a reason or a date", async () => {
    vi.mocked(listReferralRewards).mockResolvedValue([
      {
        id: "h",
        amount: 10000,
        reason: ReferralRewardReason.INVITEE_FIRST_ORDER,
        createdAt: "01/11",
        status: "HELD",
        releaseAt: "20/11/2026",
      },
    ]);
    render(await ReferralPage({}));
    const held = screen
      .getByText("Bạn bè hoàn tất đơn hàng đầu tiên")
      .closest("li") as HTMLElement;
    expect(within(held).getByText("Đang xem xét")).toBeInTheDocument();
    expect(within(held).getByText(/10\.000 xu/)).toBeInTheDocument();
    expect(within(held).queryByText(/Dự kiến nhận|20\/11/)).toBeNull();
  });

  it("S19 renders 0 xu twice and the empty text when nothing is earned", async () => {
    render(await ReferralPage({}));
    expect(screen.getAllByText("0 xu")).toHaveLength(2);
    expect(screen.getByText("Chưa có phần thưởng nào.")).toBeInTheDocument();
  });

  it("S20 still renders code and totals with an empty timeline when rewards fail to load", async () => {
    vi.mocked(getMyReferral).mockResolvedValue({
      ...baseReferral,
      pendingXu: 10000,
      releasedXu: 20000,
    });
    vi.mocked(listReferralRewards).mockResolvedValue([]);
    render(await ReferralPage({}));
    expect(screen.getByTestId("referral-code")).toHaveTextContent("ABC123");
    expect(screen.getByText("10.000 xu")).toBeInTheDocument();
    expect(screen.getByText("20.000 xu")).toBeInTheDocument();
    expect(screen.getByText("Chưa có phần thưởng nào.")).toBeInTheDocument();
  });

  it("S22 shows the 7-day rule under the redeem field", async () => {
    render(await ReferralPage({}));
    expect(
      screen.getByText(
        "Chỉ nhập được trong 7 ngày đầu và khi bạn chưa có đơn hoàn thành.",
      ),
    ).toBeInTheDocument();
  });
});

describe("/account/referral shared links", () => {
  const links = [
    {
      shortCode: "Ab3dE9x",
      target: ShareTargetType.LISTING,
      targetId: "l1",
      clickCount: 4,
      createdAt: "01/12/2026",
    },
    {
      shortCode: "inv1te0",
      target: ShareTargetType.REFERRAL,
      targetId: "REFA",
      clickCount: 2,
      createdAt: "02/12/2026",
    },
  ];
  const rowOf = (code: string) =>
    screen.getByText(`/s/${code}`).closest("tr") as HTMLElement;

  it("S27 lists the shared links and offers no delete for an invite", async () => {
    vi.mocked(listMyShareLinks).mockResolvedValue({ links, nextCursor: "20" });
    render(
      await ReferralPage({ searchParams: Promise.resolve({ links: "10" }) }),
    );
    expect(listMyShareLinks).toHaveBeenCalledWith("10");
    const shared = within(rowOf("Ab3dE9x"));
    expect(shared.getByRole("link", { name: "Sản phẩm" })).toHaveAttribute(
      "href",
      "/listing/l1",
    );
    expect(shared.getByText("4")).toBeVisible();
    expect(shared.getByRole("button", { name: "Xóa link" })).toBeVisible();
    const invite = within(rowOf("inv1te0"));
    expect(invite.getByText("Lời mời")).toBeVisible();
    expect(invite.queryByRole("button")).toBeNull();
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/account/referral?links=20",
    );
  });

  it("S28 deletes a link only after the dialog is confirmed", async () => {
    const user = setupUser();
    vi.mocked(listMyShareLinks).mockResolvedValue({ links, nextCursor: "" });
    vi.mocked(deleteShareLinkAction).mockResolvedValue({ ok: true });
    render(await ReferralPage({}));
    const open = () =>
      user.click(
        within(rowOf("Ab3dE9x")).getByRole("button", { name: "Xóa link" }),
      );
    await open();
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Hủy" }),
    );
    expect(deleteShareLinkAction).not.toHaveBeenCalled();
    await open();
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Xác nhận xóa",
      }),
    );
    expect(deleteShareLinkAction).toHaveBeenCalledTimes(1);
    expect(deleteShareLinkAction).toHaveBeenCalledWith("Ab3dE9x");
    expect(toast.success).toHaveBeenCalledWith("Đã xóa link.");
  });

  it("S29 shows why a delete was refused", async () => {
    const user = setupUser();
    vi.mocked(listMyShareLinks).mockResolvedValue({ links, nextCursor: "" });
    vi.mocked(deleteShareLinkAction).mockResolvedValue({
      ok: false,
      error: "Link này không còn tồn tại.",
    });
    render(await ReferralPage({}));
    await user.click(screen.getByRole("button", { name: "Xóa link" }));
    await user.click(screen.getByRole("button", { name: "Xác nhận xóa" }));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Link này không còn tồn tại.",
    );
  });

  it("S30 shows the rest of the page when the links cannot be read", async () => {
    vi.mocked(listMyShareLinks).mockResolvedValue(null);
    vi.mocked(getMyReferral).mockResolvedValue(baseReferral);
    const { unmount } = render(await ReferralPage({}));
    expect(
      screen.getByText("Không tải được link đã chia sẻ. Vui lòng thử lại sau."),
    ).toBeVisible();
    expect(screen.getByTestId("referral-code")).toHaveTextContent("ABC123");
    unmount();

    vi.mocked(listMyShareLinks).mockResolvedValue({
      links: [],
      nextCursor: "",
    });
    render(await ReferralPage({}));
    expect(screen.getByText("Bạn chưa chia sẻ link nào.")).toBeVisible();
  });
});
