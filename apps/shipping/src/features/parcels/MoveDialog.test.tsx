import {
  MoveRefusal,
  ParcelState,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { moveParcelAction, moveParcelsAction } = vi.hoisted(() => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));

vi.mock("./actions", () => ({ moveParcelAction, moveParcelsAction }));

import { MoveDialog } from "./MoveDialog";

const one = [{ code: "CC1", version: 3 }];
const two = [...one, { code: "CC2", version: 7 }];
const confirm = () => screen.getByRole("button", { name: /Xác nhận|Thử lại/ });

function open(to: ParcelState, parcels = one) {
  return render(<MoveDialog parcels={parcels} to={to} onClose={() => {}} />);
}

beforeEach(() => {
  moveParcelAction.mockReset();
  moveParcelsAction.mockReset();
});
afterEach(cleanup);

describe("move dialog", () => {
  it("asks before a final move and sends nothing until confirmed", async () => {
    open(ParcelState.DELIVERED);
    expect(screen.getByRole("dialog").textContent).toContain("không hoàn tác");
    expect(moveParcelAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
  });

  it("sends the same payload again after a call without an answer", async () => {
    const user = userEvent.setup();
    moveParcelsAction.mockRejectedValueOnce(new Error("timeout"));
    moveParcelsAction.mockResolvedValueOnce({ ok: true, results: [] });
    vi.spyOn(console, "error").mockImplementation(() => {});
    open(ParcelState.PICKED_UP, two);
    await user.type(screen.getByLabelText("Ghi chú"), "kho Q1");
    await user.click(confirm());
    await screen.findByRole("alert");
    await user.click(confirm());

    const [first, second] = moveParcelsAction.mock.calls;
    expect(second).toEqual(first);
    expect(first[0]).toEqual([
      {
        code: "CC1",
        toState: ParcelState.PICKED_UP,
        expectedVersion: 3,
        reason: 0,
        note: "kho Q1",
        requestKey: expect.any(String),
      },
      {
        code: "CC2",
        toState: ParcelState.PICKED_UP,
        expectedVersion: 7,
        reason: 0,
        note: "kho Q1",
        requestKey: expect.any(String),
      },
    ]);
    expect(first[0][0].requestKey).not.toBe(first[0][1].requestKey);
  });

  it("keeps the version of the opening when the page reloads", async () => {
    const user = userEvent.setup();
    moveParcelAction.mockResolvedValue({ ok: false, problem: "unavailable" });
    const view = open(ParcelState.PICKED_UP);
    await user.click(confirm());
    view.rerender(
      <MoveDialog
        parcels={[{ code: "CC1", version: 4 }]}
        to={ParcelState.PICKED_UP}
        onClose={() => {}}
      />,
    );
    await user.click(confirm());
    const [first, second] = moveParcelAction.mock.calls;
    expect(second).toEqual(first);
    expect(screen.getByRole("alert").textContent).toContain(
      "Chưa chuyển được, vui lòng thử lại",
    );
  });

  it("says that one parcel may have moved when no answer came", async () => {
    const user = userEvent.setup();
    moveParcelAction.mockRejectedValue(new Error("network"));
    open(ParcelState.PICKED_UP);
    await user.click(confirm());
    expect(screen.getByRole("alert").textContent).toContain(
      "Kiện có thể đã được chuyển",
    );
  });

  it("makes a new key when the note is edited after a send", async () => {
    const user = userEvent.setup();
    moveParcelAction.mockResolvedValue({ ok: false, problem: "unavailable" });
    open(ParcelState.PICKED_UP);
    await user.click(confirm());
    await user.type(screen.getByLabelText("Ghi chú"), "x");
    await user.click(confirm());
    const [first, second] = moveParcelAction.mock.calls;
    expect(second[0].requestKey).not.toBe(first[0].requestKey);
  });

  it("wants a reason for a failed delivery", async () => {
    const user = userEvent.setup();
    moveParcelAction.mockResolvedValue({
      ok: true,
      results: [{ code: "CC1", refusal: null }],
    });
    open(ParcelState.DELIVERY_FAILED);
    await user.click(confirm());
    expect(moveParcelAction).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog").textContent).toContain("Cần chọn lý do");
    await user.selectOptions(screen.getByLabelText(/Lý do/), "1");
    await user.click(confirm());
    expect(moveParcelAction.mock.calls[0][0].reason).toBe(1);
  });

  it("shows a result for each parcel and offers no second send", async () => {
    const user = userEvent.setup();
    moveParcelsAction.mockResolvedValue({
      ok: true,
      results: [
        { code: "CC1", refusal: null },
        { code: "CC2", refusal: MoveRefusal.VERSION_CHANGED },
      ],
    });
    open(ParcelState.PICKED_UP, two);
    await user.click(confirm());
    const items = await screen.findAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      "CC1: Đã chuyển",
      "CC2: Kiện vừa được cập nhật, hãy xem lại",
    ]);
    expect(screen.queryByRole("button", { name: /Xác nhận|Thử lại/ })).toBe(
      null,
    );
  });

  it("says that some parcels may have moved", async () => {
    const user = userEvent.setup();
    moveParcelsAction.mockResolvedValue({ ok: false, problem: "partial" });
    open(ParcelState.PICKED_UP, two);
    await user.click(confirm());
    expect((await screen.findByRole("alert")).textContent).toContain(
      "Một số kiện có thể đã được chuyển",
    );
  });
});
