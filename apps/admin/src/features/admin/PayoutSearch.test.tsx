import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { PayoutSearch } from "./PayoutSearch";
import { payoutRow } from "./testing/payoutRow";

const actions = vi.hoisted(() => ({
  approvePayoutAction: vi.fn(),
  payPayoutAction: vi.fn(),
  failPayoutAction: vi.fn(),
  rejectPayoutAction: vi.fn(),
  findPayoutAction: vi.fn(),
}));
vi.mock("./payoutActions", () => actions);
const router = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const CODE = "AGR0TEST0TEST01";
const search = <PayoutSearch linkUsers linkWallets canDecide />;
const submit = (code: string) => {
  fireEvent.change(screen.getByLabelText("Tìm theo mã chuyển khoản"), {
    target: { value: code },
  });
  fireEvent.click(screen.getByRole("button", { name: "Tìm" }));
};
const found = (status: "COMPLETED" | "FAILED") => ({
  code: CODE,
  rows: [payoutRow({ status, transferCode: CODE })],
  error: "",
});
const sentCodes = () =>
  actions.findPayoutAction.mock.calls.map((c) =>
    (c[1] as FormData).get("code"),
  );

beforeEach(() => {
  vi.clearAllMocks();
  actions.failPayoutAction.mockResolvedValue({ ok: true, message: "xong" });
});
afterEach(cleanup);

describe("PayoutSearch", () => {
  it("finds the payout of a code and reads it again after a decision", async () => {
    actions.findPayoutAction
      .mockResolvedValueOnce(found("COMPLETED"))
      .mockResolvedValue(found("FAILED"));
    render(search);
    submit(CODE.toLowerCase());
    await waitFor(() => screen.getByText("Kết quả tìm", { selector: "h2" }));
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(
      screen.getByRole("button", { name: "Ngân hàng trả lại tiền" }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận tiền đã trở lại" }),
    );
    await waitFor(() => screen.getByText("Không thành công"));
    expect(sentCodes()).toEqual([CODE.toLowerCase(), CODE]);
    expect(
      screen.queryByRole("button", { name: "Ngân hàng trả lại tiền" }),
    ).toBeNull();
  });

  it("posts the code and puts it into no address", async () => {
    const html = renderToString(search);
    expect(html).toMatch(/<form[^>]*action="javascript:/);
    actions.findPayoutAction.mockResolvedValue(found("COMPLETED"));
    const { container } = render(search);
    const form = container.querySelector("form") as HTMLFormElement;
    expect(form.getAttribute("method")?.toLowerCase() ?? "post").toBe("post");
    expect(form.getAttribute("onsubmit")).toBeNull();
    submit(CODE);
    await waitFor(() => screen.getByText("Kết quả tìm", { selector: "h2" }));
    for (const link of container.querySelectorAll("a")) {
      expect(link.getAttribute("href")).not.toContain(CODE);
    }
    expect(window.location.href).not.toContain(CODE);
  });

  it("keeps a wrong code in its field and ties the error to it", async () => {
    const wrong = "Mã chuyển khoản gồm AGR và 12 chữ cái hoặc chữ số.";
    actions.findPayoutAction.mockResolvedValue({
      code: "",
      rows: null,
      error: "",
      typed: "AGR123",
      codeError: wrong,
    });
    render(search);
    submit("AGR123");
    const field = screen.getByLabelText("Tìm theo mã chuyển khoản");
    await waitFor(() => expect(field).toHaveAccessibleDescription(wrong));
    expect(field).toHaveValue("AGR123");
    expect(screen.getAllByText(wrong)).toHaveLength(1);
    expect(await violations(document.body)).toEqual([]);
  });

  it("tells an empty result from a failed search", async () => {
    const NONE = "Không có yêu cầu rút tiền nào với mã chuyển khoản này.";
    actions.findPayoutAction
      .mockResolvedValueOnce({ code: CODE, rows: [], error: "" })
      .mockResolvedValue({
        code: CODE,
        rows: null,
        error: "Chưa tải được kết quả. Vui lòng thử lại.",
      });
    render(search);
    submit(CODE);
    await waitFor(() => screen.getByText(NONE));
    submit(CODE);
    await waitFor(() =>
      screen.getByText("Chưa tải được kết quả. Vui lòng thử lại."),
    );
    expect(screen.queryByText(NONE)).toBeNull();
  });
});
