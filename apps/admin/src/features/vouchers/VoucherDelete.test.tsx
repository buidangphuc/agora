import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { VoucherDelete } from "./VoucherDelete";
import { VoucherListView } from "./VoucherListView";
import { deleteVoucherAction } from "./actions";

const push = vi.hoisted(() => vi.fn());

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push, refresh: vi.fn() }),
}));
vi.mock("./actions", () => ({
  deactivateVoucherAction: vi.fn(),
  deleteVoucherAction: vi.fn(),
}));

const now = new Date("2026-12-25T00:00:00.000Z");
const voucher = {
  id: "v-1",
  code: "SALE11",
  scope: "platform" as const,
  sellerId: "",
  discountType: "percent" as const,
  discountValue: 10,
  minSpend: 0,
  maxDiscount: 0,
  quota: 5,
  used: 0,
  active: false,
  startsAt: "2026-01-01T00:00:00.000Z",
  endsAt: "2099-01-01T00:00:00.000Z",
};

const NAME = "Xóa voucher";
const dialog = () => screen.getByRole("dialog");
const confirm = () =>
  within(dialog()).getByRole("button", { name: "Xác nhận xóa" });

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

describe("VoucherDelete", () => {
  it("shows on stopped and ended vouchers only", () => {
    const running = { ...voucher, active: true };
    render(
      <VoucherListView
        canEdit
        vouchers={[
          { ...running, id: "1", code: "RUNNING" },
          {
            ...running,
            id: "2",
            code: "UPCOMING",
            startsAt: "2098-01-01T00:00:00.000Z",
          },
          { ...running, id: "3", code: "USEDUP", used: 5 },
          { ...voucher, id: "4", code: "STOPPED" },
          {
            ...running,
            id: "5",
            code: "ENDED",
            endsAt: "2026-12-24T00:00:00.000Z",
          },
        ]}
        nextCursor=""
        cursor=""
        now={now}
      />,
    );
    const deletable = screen
      .getAllByTestId("voucher-row")
      .filter((row) => within(row).queryByRole("button", { name: NAME }))
      .map((row) => within(row).getAllByRole("link")[0].textContent);
    expect(deletable).toEqual(["STOPPED", "ENDED"]);
  });

  it("deletes once after the confirmation", async () => {
    vi.mocked(deleteVoucherAction).mockResolvedValue({ ok: true });
    render(<VoucherDelete voucher={voucher} now={now} />);
    fireEvent.click(screen.getByRole("button", { name: NAME }));
    expect(dialog()).toHaveTextContent("SALE11");
    expect(dialog()).toHaveTextContent(/không hoàn tác được/);
    expect(deleteVoucherAction).not.toHaveBeenCalled();
    fireEvent.click(confirm());
    fireEvent.click(confirm());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(deleteVoucherAction).toHaveBeenCalledTimes(1);
    expect(deleteVoucherAction).toHaveBeenCalledWith("v-1");
    expect(push).not.toHaveBeenCalled();
  });

  it("returns to the list from the voucher page", async () => {
    vi.mocked(deleteVoucherAction).mockResolvedValue({ ok: true });
    render(<VoucherDelete voucher={voucher} now={now} toList />);
    fireEvent.click(screen.getByRole("button", { name: NAME }));
    fireEvent.click(confirm());
    await waitFor(() => expect(push).toHaveBeenCalledWith("/admin/vouchers"));
  });

  it("keeps the dialog open with the reason of a refusal", async () => {
    vi.mocked(deleteVoucherAction).mockResolvedValue({
      ok: false,
      error: "Chưa xóa được",
    });
    render(<VoucherDelete voucher={voucher} now={now} toList />);
    fireEvent.click(screen.getByRole("button", { name: NAME }));
    fireEvent.click(confirm());
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent(
      "Chưa xóa được",
    );
    expect(push).not.toHaveBeenCalled();
  });
});
