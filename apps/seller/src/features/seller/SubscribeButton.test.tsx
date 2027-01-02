import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SubscribeButton } from "./SubscribeButton";
import { subscribeAction } from "./actions";

vi.mock("./actions", () => ({ subscribeAction: vi.fn() }));
const toastSuccess = vi.fn();
const toastError = vi.fn();
const toastWarning = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
    warning: toastWarning,
  }),
}));

const PERIOD_END = "2026-12-12T18:30:00.000Z";

const activated = (
  planId: string,
  tier: "FREE" | "PRO" | "PREMIUM",
  active = true,
) => ({
  ok: true as const,
  data: {
    planId,
    tier,
    active,
    currentPeriodEnd: PERIOD_END,
    autoRenew: true,
  },
});

const upgrade = () => (
  <SubscribeButton
    planId="pro"
    price={199000}
    termDays={30}
    direction="upgrade"
    currentPlanId="free"
  />
);

const downgrade = () => (
  <SubscribeButton
    planId="free"
    price={0}
    termDays={30}
    direction="downgrade"
    currentPlanId="pro"
    periodEnd={PERIOD_END}
  />
);

const openUpgrade = () => {
  render(upgrade());
  fireEvent.click(screen.getByRole("button", { name: "Nâng cấp" }));
};

const confirm = () => screen.getByRole("button", { name: "Xác nhận đăng ký" });

beforeEach(() => vi.clearAllMocks());

describe("SubscribeButton", () => {
  it("current plan cannot be re-subscribed: disabled Gói hiện tại button", () => {
    render(
      <SubscribeButton
        planId="free"
        price={0}
        termDays={30}
        direction="current"
        currentPlanId="free"
      />,
    );
    const button = screen.getByRole("button", { name: "Gói hiện tại" });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("aria-disabled", "true");
  });

  it("downgrade button reads Hạ gói and is enabled", () => {
    render(downgrade());
    expect(screen.getByRole("button", { name: "Hạ gói" })).toBeEnabled();
    expect(screen.queryByRole("button", { name: "Đăng ký" })).toBeNull();
  });

  it("upgrade dialog states price before any write", () => {
    openUpgrade();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("199.000đ");
    expect(dialog).toHaveTextContent("số dư ví của bạn, gồm cả tiền đang giữ");
    expect(dialog).toHaveTextContent(
      "Nâng cấp có hiệu lực ngay, tính đủ giá gói mới, không hoàn tiền phần còn lại, chu kỳ 30 ngày mới.",
    );
    expect(subscribeAction).not.toHaveBeenCalled();
  });

  it("downgrade dialog names the period end", () => {
    render(downgrade());
    fireEvent.click(screen.getByRole("button", { name: "Hạ gói" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Hạ gói có hiệu lực từ ngày 13/12/2026 (hết chu kỳ hiện tại).",
    );
    expect(dialog).not.toHaveTextContent("Nâng cấp có hiệu lực ngay");
    expect(subscribeAction).not.toHaveBeenCalled();
  });

  it("confirm calls subscribe once", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(subscribeAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    openUpgrade();
    fireEvent.click(confirm());
    await waitFor(() => expect(confirm()).toBeDisabled());
    fireEvent.click(confirm());
    expect(subscribeAction).toHaveBeenCalledTimes(1);
    expect(subscribeAction).toHaveBeenCalledWith("pro");
    resolve(activated("pro", "PRO"));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã đăng ký gói Pro"),
    );
    expect(toastError).not.toHaveBeenCalled();
  });

  it("downgrade that keeps the current plan names the switch date", async () => {
    vi.mocked(subscribeAction).mockResolvedValue(activated("pro", "PRO"));
    render(downgrade());
    fireEvent.click(screen.getByRole("button", { name: "Hạ gói" }));
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Sẽ chuyển sang gói đã chọn từ 13/12/2026",
      ),
    );
    expect(toastWarning).not.toHaveBeenCalled();
  });

  it("downgrade of a lapsed plan says the seller is on the free plan", async () => {
    vi.mocked(subscribeAction).mockResolvedValue(
      activated("pro", "PRO", false),
    );
    render(downgrade());
    fireEvent.click(screen.getByRole("button", { name: "Hạ gói" }));
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Gói trả phí đã hết hạn. Bạn đang dùng gói Miễn phí.",
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("another activated plan warns with its name", async () => {
    vi.mocked(subscribeAction).mockResolvedValue(
      activated("premium", "PREMIUM"),
    );
    openUpgrade();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Gói đang hoạt động là Premium, không phải gói bạn vừa chọn.",
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("upgrade that returns the current plan warns", async () => {
    vi.mocked(subscribeAction).mockResolvedValue(activated("free", "FREE"));
    openUpgrade();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Gói đang hoạt động là Miễn phí, không phải gói bạn vừa chọn.",
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("denied subscribe shows an error and no change", async () => {
    vi.mocked(subscribeAction).mockResolvedValue({
      ok: false,
      error: "Đăng ký gói thất bại.",
    });
    openUpgrade();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Đăng ký gói thất bại.",
      ),
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(screen.queryByRole("link", { name: "Xem ví" })).toBeNull();
  });

  it("insufficient balance is explained with a wallet link and nothing changes", async () => {
    const message = "Số dư ví không đủ để trả gói này.";
    vi.mocked(subscribeAction).mockResolvedValue({ ok: false, error: message });
    openUpgrade();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toHaveTextContent(message),
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(screen.getByRole("link", { name: "Xem ví" })).toHaveAttribute(
      "href",
      "/seller/wallet",
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });
});
