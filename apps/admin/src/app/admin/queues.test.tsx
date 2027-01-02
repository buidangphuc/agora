import { existsSync } from "node:fs";
import { resolve } from "node:path";

import { UndoQueue } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { AuditLogView } from "@/features/admin/AuditLogView";
import { CodFlagsView } from "@/features/admin/CodFlagsView";
import { KycQueueView } from "@/features/admin/KycQueueView";
import { ModerationQueueView } from "@/features/admin/ModerationQueueView";
import { PayoutsView } from "@/features/admin/PayoutsView";
import { PlansView } from "@/features/admin/PlansView";
import { ReferralRewardsView } from "@/features/admin/ReferralRewardsView";
import { ReportsView } from "@/features/admin/ReportsView";
import { ReviewsView } from "@/features/admin/ReviewsView";
import { CampaignListView } from "@/features/campaigns/CampaignListView";
import { AdjustmentsView } from "@/features/finance/AdjustmentsView";
import { DebtsView } from "@/features/finance/DebtsView";
import { WalletView } from "@/features/finance/WalletView";
import { XuLiabilityCard } from "@/features/finance/XuLiabilityCard";
import { OrderUnavailable } from "@/features/orders/OrderRefusal";
import { ShopsView } from "@/features/shops/ShopsView";
import { StaffListView } from "@/features/staff/StaffListView";
import { StaffRefusal } from "@/features/staff/StaffRefusal";
import { UndoWorkView } from "@/features/undos/UndoWorkView";
import { VoucherStateBadge } from "@/features/vouchers/VoucherDetails";
import { VoucherListView } from "@/features/vouchers/VoucherListView";
import type { VoucherView } from "@/lib/gateway/vouchers";

const refresh = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh, push: vi.fn(), replace: vi.fn() }),
}));

const trail = { back: ["c1"], page: "3" };
const paged = { cursor: "c2", nextCursor: "c3", trail };

function toneClass(meaning: StatusMeaning) {
  const view = render(<StatusTag meaning={meaning}>tone</StatusTag>);
  const name = screen.getByText("tone").className;
  view.unmount();
  return name;
}

const payouts = (over: object = {}) => (
  <PayoutsView
    rows={[]}
    nextCursor=""
    status="PENDING"
    linkUsers={false}
    linkWallets={false}
    canDecide={false}
    canRefunds={false}
    now={0}
    {...over}
  />
);
const kyc = (over: object = {}) => (
  <KycQueueView
    items={[]}
    nextCursor=""
    status="PENDING"
    canOpen={false}
    canDecide={false}
    {...over}
  />
);
const reports = (over: object = {}) => (
  <ReportsView
    reports={[]}
    nextCursor=""
    status="OPEN"
    canDecideListing={false}
    canClose={false}
    canViewReviews={false}
    {...over}
  />
);
const audit = (over: object = {}) => (
  <AuditLogView events={[]} nextCursor="" params={{}} {...over} />
);
const campaigns = (over: object = {}) => (
  <CampaignListView
    campaigns={[]}
    nextCursor=""
    cursor=""
    filter="all"
    flashSaleDisabled={false}
    canEdit={false}
    {...over}
  />
);
const vouchers = (over: object = {}) => (
  <VoucherListView
    vouchers={[]}
    nextCursor=""
    cursor=""
    now={new Date(0)}
    canEdit={false}
    {...over}
  />
);
const shops = (cursor: string, over: object = {}) => (
  <ShopsView
    rows={[]}
    provinces={{}}
    nextCursor=""
    filters={{ query: "", ownerId: "", status: "", cursor }}
    canSuspend={false}
    {...over}
  />
);
const staff = (over: object = {}) => (
  <StaffListView members={[]} groups={[]} nextCursor="" {...over} />
);
const referrals = (over: object = {}) => (
  <ReferralRewardsView
    rows={[]}
    nextCursor=""
    status="HELD"
    linkUsers={false}
    canDecide={false}
    {...over}
  />
);
const codFlags = (over: object = {}) => (
  <CodFlagsView
    rows={[]}
    nextCursor=""
    status="OPEN"
    canDecide={false}
    linkSeller={false}
    {...over}
  />
);
const moderation = (over: object = {}) => (
  <ModerationQueueView
    items={[]}
    nextCursor=""
    basePath="/admin/listings"
    canDecide={false}
    {...over}
  />
);
const debts = (
  over: { cursor?: string; trail?: Record<string, string[] | string> },
  nextCursor = "",
) => (
  <DebtsView
    list={{ status: "ok", rows: [], nextCursor }}
    linkOrders={false}
    linkPayouts={false}
    canAdjust={false}
    now={0}
    {...over}
  />
);
const wallet = (nextCursor: string, over: object = {}) => (
  <WalletView
    seller="s-1"
    balance={{ status: "unavailable" }}
    ledger={{ status: "ok", rows: [], nextCursor }}
    {...over}
  />
);
const undos = (over: object = {}) => (
  <UndoWorkView
    counts={[{ queue: UndoQueue.NOT_BOOKED, count: 1, oldestSince: "" }]}
    queue={UndoQueue.NOT_BOOKED}
    items={[]}
    cursor=""
    nextCursor=""
    canDecide={false}
    canRetry={false}
    canCloseHold={false}
    linkOrder={false}
    {...over}
  />
);

beforeEach(() => refresh.mockReset());

const href = (name: string) =>
  screen.getByRole("link", { name }).getAttribute("href");

describe("a queue can go back", () => {
  it.each([
    ["payouts", payouts(paged), "/admin/payouts?status=pending&"],
    ["identity checks", kyc(paged), "/admin/kyc?status=pending&"],
    ["reports", reports(paged), "/admin/reports?status=OPEN&"],
    ["audit", audit(paged), "/admin/audit?"],
    ["campaigns", campaigns(paged), "/admin/campaigns?"],
    ["vouchers", vouchers(paged), "/admin/vouchers?"],
    ["shops", shops("c2", { nextCursor: "c3", trail }), "/admin/shops?"],
    ["staff", staff(paged), "/admin/staff?"],
    ["referrals", referrals(paged), "/admin/referrals?status=HELD&"],
    ["cash flags", codFlags(paged), "/admin/cod-flags?status=open&"],
    ["moderation", moderation(paged), "/admin/listings?"],
    ["debts", debts({ cursor: "c2", trail }, "c3"), "/admin/debts?"],
    [
      "wallet ledger",
      wallet("c3", { cursor: "c2", trail }),
      "/admin/wallets?seller=s-1&",
    ],
    ["work queue", undos(paged), "/admin/undos?queue=not_booked&"],
  ])("offers first, previous and next on %s", (_name, element, base) => {
    render(element);
    expect(href("Trang trước")).toBe(`${base}cursor=c1&page=2`);
    expect(href("Trang sau")).toBe(`${base}cursor=c3&back=c1&back=c2&page=4`);
    expect(href("Trang đầu")).toBe(base.slice(0, -1));
  });

  it("pages the two lists of the adjustments apart", () => {
    render(
      <AdjustmentsView
        params={{ seller: "", cursor: "a2", items: "i2" }}
        trail={{ page: "2", items_page: "2" }}
        items={{ status: "ok", rows: [], nextCursor: "i3" }}
        list={{ status: "ok", rows: [], nextCursor: "a3" }}
        linkOrders={false}
        now={0}
      />,
    );
    const all = (name: string) =>
      screen.getAllByRole("link", { name }).map((a) => a.getAttribute("href"));
    expect(all("Trang trước")).toEqual([
      "/admin/adjustments?cursor=a2&page=2",
      "/admin/adjustments?items=i2&items_page=2",
    ]);
  });
});

describe("the chosen filter of a queue is visible", () => {
  it.each([
    ["payouts", payouts(), "Lọc yêu cầu rút tiền"],
    ["identity checks", kyc(), "Lọc hồ sơ xác minh"],
    ["reports", reports(), "Lọc báo cáo"],
    ["campaigns", campaigns(), "Lọc theo trạng thái"],
    ["referrals", referrals(), "Lọc thưởng giới thiệu"],
    ["cash flags", codFlags(), "Lọc cảnh báo hoàn tiền COD"],
    [
      "reviews",
      <ReviewsView
        key="r"
        listing="l-1"
        rating={0}
        page={1}
        canHide={false}
        total={0}
        rows={[]}
      />,
      "Trạng thái đánh giá",
    ],
  ])("marks it on %s", (_name, element, nav) => {
    render(element);
    const links = [
      ...screen.getByRole("navigation", { name: nav }).querySelectorAll("a"),
    ];
    const chosen = links.filter((a) => a.hasAttribute("aria-current"));
    expect(chosen).toHaveLength(1);
    const other = links.find((a) => a !== chosen[0]) as HTMLElement;
    expect(chosen[0]?.className).toContain("bg-action-primary");
    expect(other.className).not.toContain("bg-action-primary");
  });
});

describe("a failed queue read offers a retry", () => {
  it.each([
    ["payouts", payouts({ error: "Không tải được." })],
    [
      "a refused page",
      <OrderUnavailable
        key="o"
        title="Báo cáo"
        description="Không tải được."
      />,
    ],
    ["staff", <StaffRefusal key="s" title="Nhân viên" forbidden={false} />],
    ["audit", audit({ error: "unavailable" })],
    ["campaigns", campaigns({ error: "unavailable" })],
    ["vouchers", vouchers({ error: "unavailable" })],
    ["plans", <PlansView key="p" plans={[]} error="unavailable" />],
    ["xu", <XuLiabilityCard key="x" xu={null} />],
    [
      "reviews",
      <ReviewsView
        key="r"
        listing="l-1"
        rating={0}
        page={1}
        canHide={false}
        total={0}
        rows={[]}
        error="Không tải được."
      />,
    ],
    ["wallet balance", wallet("")],
    ["work queue", undos({ error: "unavailable" })],
  ])("reads again on %s", async (_name, element) => {
    render(element);
    expect(screen.getByRole("alert")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("offers no retry for a range typed wrong", () => {
    render(audit({ error: "invalid_range" }));
    expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });
});

describe("a queue state is a tag", () => {
  const tagged = (text: string, meaning: StatusMeaning) =>
    expect(
      screen
        .getAllByText(text)
        .some((el) => el.className === toneClass(meaning)),
    ).toBe(true);

  it("tags a shop", () => {
    render(
      shops("", {
        rows: [
          {
            shopId: "1",
            name: "A",
            slug: "a",
            ownerId: "o",
            province: 1,
            status: "suspended",
            suspendReason: "",
          },
        ],
      }),
    );
    tagged("Tạm dừng", "refused");
  });

  it("tags a used up voucher as done", () => {
    render(
      <VoucherStateBadge
        voucher={
          {
            active: true,
            startsAt: "",
            endsAt: "",
            used: 1,
            quota: 1,
          } as VoucherView
        }
        now={new Date(0)}
      />,
    );
    expect(screen.getByTestId("voucher-state").className).toBe(
      toneClass("done"),
    );
  });

  it("tags a report", () => {
    render(
      reports({
        reports: [
          {
            id: "r1",
            listingId: "l",
            reason: 0,
            note: "",
            reporterId: "u",
            status: "open",
            createdAt: "2026-01-01T00:00:00Z",
            resolutionNote: "",
          },
        ],
      }),
    );
    expect(
      screen.getByRole("table", { name: "Báo cáo vi phạm" }),
    ).toBeDefined();
    tagged("Đang mở", "waiting");
  });
});

describe("a queue shows that it is loading", () => {
  it.each([
    "payouts",
    "kyc",
    "listings",
    "reviews",
    "reports",
    "audit",
    "campaigns",
    "vouchers",
    "shops",
    "staff",
    "staff/groups",
    "referrals",
    "cod-flags",
    "plans",
    "debts",
    "adjustments",
    "wallets",
    "undos",
  ])("has a loading state: %s", (route) => {
    expect(existsSync(resolve(__dirname, route, "loading.tsx"))).toBe(true);
  });
});

describe("the overview", () => {
  it("calls its money goods value, not revenue", async () => {
    const { metadata } = await import("./cockpit/page");
    expect(metadata.description).toContain("giá trị hàng bán");
    expect(metadata.description).not.toContain("doanh thu");
  });
});
