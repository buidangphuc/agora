import { violations } from "@fe-platform/ui/testing/axe";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { PayoutButton, validatePayoutAmount } from "./PayoutButton";
import { requestPayoutAction } from "./actions";

vi.mock("./actions", () => ({ requestPayoutAction: vi.fn() }));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

beforeEach(() => vi.resetAllMocks());

function fillBankDetails(accountNumber = "0123456789") {
  fireEvent.change(screen.getByLabelText(/Ngân hàng/), {
    target: { value: "VCB" },
  });
  fireEvent.change(screen.getByLabelText(/Số tài khoản/), {
    target: { value: accountNumber },
  });
  fireEvent.change(screen.getByLabelText(/Tên chủ tài khoản/), {
    target: { value: "NGUYEN VAN A" },
  });
}

function openAndFill() {
  fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
  fillBankDetails();
}

function confirm() {
  fireEvent.click(screen.getByRole("button", { name: "Xác nhận rút tiền" }));
}

describe("PayoutButton", () => {
  it("is disabled with an explanation when the balance is 0", () => {
    render(<PayoutButton sellerId="s1" withdrawable={0} />);
    const button = screen.getByRole("button", { name: "Rút tiền" });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByText("Chưa có số tiền có thể rút.")).toBeInTheDocument();
  });

  it("asks for confirmation first, then pends and toasts", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(requestPayoutAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    render(<PayoutButton sellerId="s1" withdrawable={500000} />);
    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(requestPayoutAction).not.toHaveBeenCalled();
    expect(screen.getByLabelText(/Số tiền/)).toHaveValue(500000);

    fillBankDetails();
    confirm();
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xác nhận rút tiền" }),
      ).toBeDisabled(),
    );
    expect(requestPayoutAction).toHaveBeenCalledWith(
      "s1",
      {
        amount: 500000,
        bankCode: "VCB",
        accountNumber: "0123456789",
        accountName: "NGUYEN VAN A",
      },
      expect.stringMatching(/^[A-Za-z0-9._:-]{1,64}$/),
    );
    resolve({ ok: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(toastSuccess).toHaveBeenCalledWith("Đã tạo lệnh rút tiền");
  });

  it("refuses an amount above what can be paid out", () => {
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
    fireEvent.change(screen.getByLabelText(/Số tiền/), {
      target: { value: "2000" },
    });
    expect(
      screen.getByText("Số tiền vượt quá số tiền có thể rút."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Xác nhận rút tiền" }),
    ).toBeDisabled();
    expect(requestPayoutAction).not.toHaveBeenCalled();
  });

  it("keeps the Modal open with an Alert on failure", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: "Từ chối",
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Từ chối"),
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });
});

describe("payout bank details", () => {
  it("cannot be confirmed without valid bank details", () => {
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
    const button = screen.getByRole("button", { name: "Xác nhận rút tiền" });
    expect(button).toBeDisabled();
    for (const number of ["12345", "1".repeat(20), "12 34 56 78"]) {
      fillBankDetails(number);
      expect(button).toBeDisabled();
      expect(
        screen.getByText("Số tài khoản gồm 6 đến 19 chữ số."),
      ).toBeInTheDocument();
    }
    fillBankDetails();
    expect(button).toBeEnabled();
    fireEvent.change(screen.getByLabelText(/Tên chủ tài khoản/), {
      target: { value: "  " },
    });
    expect(button).toBeDisabled();
  });

  it("keeps the fields editable after a refusal", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: "Từ chối",
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Từ chối"),
    );
    for (const label of [
      /Số tiền/,
      /Ngân hàng/,
      /Số tài khoản/,
      /Tên chủ tài khoản/,
    ]) {
      expect(screen.getByLabelText(label)).toBeEnabled();
    }
  });

  it.each([
    [
      "an unanswered result",
      () => Promise.resolve({ ok: false, error: "Chưa rõ", unanswered: true }),
    ],
    ["a lost connection", () => Promise.reject(new Error("network"))],
  ])(
    "locks the fields while an attempt has no answer and resends the same submission: %s",
    async (_name, attempt) => {
      vi.mocked(requestPayoutAction).mockImplementationOnce(attempt as never);
      const { rerender } = render(
        <PayoutButton sellerId="s1" withdrawable={1000} />,
      );
      openAndFill();
      confirm();
      await waitFor(() =>
        expect(screen.getAllByRole("alert").length).toBeGreaterThan(0),
      );
      fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

      rerender(<PayoutButton sellerId="s1" withdrawable={0} />);
      fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
      expect(screen.getByLabelText(/Số tiền/)).toHaveValue(1000);
      expect(screen.getByLabelText(/Số tài khoản/)).toHaveValue("0123456789");
      for (const label of [
        /Số tiền/,
        /Ngân hàng/,
        /Số tài khoản/,
        /Tên chủ tài khoản/,
      ]) {
        expect(screen.getByLabelText(label)).toBeDisabled();
      }

      vi.mocked(requestPayoutAction).mockResolvedValueOnce({ ok: true });
      confirm();
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      const [first, second] = vi.mocked(requestPayoutAction).mock.calls;
      expect(second).toEqual(first);
      expect(toastSuccess).toHaveBeenCalledWith("Đã tạo lệnh rút tiền");
    },
  );

  it("keeps the submission locked when the retry of an unanswered attempt is refused", async () => {
    vi.mocked(requestPayoutAction)
      .mockResolvedValueOnce({ ok: false, error: "Chưa rõ", unanswered: true })
      .mockResolvedValueOnce({ ok: false, error: "Từ chối" })
      .mockResolvedValueOnce({ ok: true });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent("Chưa rõ"),
    );
    confirm();
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent("Từ chối"),
    );
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("Từ chối")).toBeInTheDocument();
    expect(screen.getByLabelText(/Số tài khoản/)).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
    for (const label of [
      /Số tiền/,
      /Ngân hàng/,
      /Số tài khoản/,
      /Tên chủ tài khoản/,
    ]) {
      expect(screen.getByLabelText(label)).toBeDisabled();
    }
    confirm();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const [first, second, third] = vi.mocked(requestPayoutAction).mock.calls;
    expect(second).toEqual(first);
    expect(third).toEqual(first);

    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
    expect(screen.getByLabelText(/Số tài khoản/)).toBeEnabled();
  });
});

describe("seller-kyc-ui: payout verification messages", () => {
  const VERIFY = "Cần xác minh danh tính để rút tiền";
  const RETRY = "Chưa kiểm tra được trạng thái xác minh, vui lòng thử lại sau";

  it("A refused payout shows the verification message with a link", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: VERIFY,
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    const dialog = await screen.findByRole("dialog");
    await waitFor(() => expect(dialog).toHaveTextContent(VERIFY));
    expect(
      within(dialog).getByRole("link", { name: /xác minh/i }),
    ).toHaveAttribute("href", "/seller/verification");
  });

  it("Verification outage during payout shows a retry message and re-enables confirm", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: RETRY,
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(RETRY),
    );
    expect(
      screen.getByRole("button", { name: "Xác nhận rút tiền" }),
    ).toBeEnabled();
    expect(screen.queryByRole("link", { name: /xác minh/i })).toBeNull();
  });

  it("A verified seller sees no notice and can pay out", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({ ok: true });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(toastSuccess).toHaveBeenCalledWith("Đã tạo lệnh rút tiền");
    expect(screen.queryByText(VERIFY)).toBeNull();
  });
});

describe("wallet payout idempotency key", () => {
  async function submitOnce() {
    vi.mocked(requestPayoutAction).mockResolvedValueOnce({ ok: true });
    openAndFill();
    confirm();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  }

  it("sends a key matching [A-Za-z0-9._:-]{1,64}", async () => {
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    await submitOnce();
    const key = vi.mocked(requestPayoutAction).mock.calls[0]?.[2];
    expect(key).toMatch(/^[A-Za-z0-9._:-]{1,64}$/);
  });

  it("sends a different key for two submissions", async () => {
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    await submitOnce();
    await submitOnce();
    const keys = vi
      .mocked(requestPayoutAction)
      .mock.calls.map((call) => call[2]);
    expect(keys).toHaveLength(2);
    expect(keys[0]).not.toEqual(keys[1]);
  });

  it("reuses the key when the same submission is retried after a failure", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: "Từ chối",
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    await waitFor(() => expect(screen.getByRole("alert")).toBeInTheDocument());
    confirm();
    await waitFor(() => expect(requestPayoutAction).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(requestPayoutAction).mock.calls;
    expect(first?.[2]).toBeTruthy();
    expect(second?.[2]).toEqual(first?.[2]);
  });
});

describe("validatePayoutAmount", () => {
  it("accepts a whole amount within the balance", () => {
    expect(validatePayoutAmount("500", 1000)).toBeNull();
    expect(validatePayoutAmount("", 1000)).not.toBeNull();
    expect(validatePayoutAmount("0", 1000)).not.toBeNull();
    expect(validatePayoutAmount("1.5", 1000)).not.toBeNull();
    expect(validatePayoutAmount("1001", 1000)).not.toBeNull();
  });
});

describe("PayoutButton accessibility", () => {
  it("the dialog with refused fields and a failed request has no axe violations", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({
      ok: false,
      error: "Từ chối",
    });
    render(<PayoutButton sellerId="s1" withdrawable={1000} />);
    openAndFill();
    confirm();
    expect(await screen.findByRole("alert")).toHaveTextContent("Từ chối");
    fireEvent.change(screen.getByLabelText(/Số tiền/), {
      target: { value: "2000" },
    });
    fireEvent.change(screen.getByLabelText(/Số tài khoản/), {
      target: { value: "12" },
    });
    expect(document.querySelectorAll("[aria-invalid=true]")).toHaveLength(2);
    expect(await violations(document.body)).toEqual([]);
  });
});

describe("payout to the last account", () => {
  const last = {
    payoutId: "po-9",
    bankCode: "VCB",
    accountNumber: "******6789",
    accountName: "NGUYEN VAN A",
  };

  function openDialog() {
    render(
      <PayoutButton sellerId="s1" withdrawable={500000} lastAccount={last} />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
  }

  it("offers the account of the last payout and sends only its payout", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({ ok: true });
    openDialog();
    expect(screen.getByRole("radio", { name: /\*{6}6789/ })).toBeChecked();
    expect(screen.queryByLabelText(/Số tài khoản/)).toBeNull();
    expect(await violations(screen.getByRole("dialog"))).toEqual([]);
    confirm();
    await waitFor(() => expect(requestPayoutAction).toHaveBeenCalled());
    expect(vi.mocked(requestPayoutAction).mock.calls[0][1]).toEqual({
      amount: 500000,
      fromPayoutId: "po-9",
    });
  });

  it("takes another account when the seller asks for it", async () => {
    vi.mocked(requestPayoutAction).mockResolvedValue({ ok: true });
    openDialog();
    fireEvent.click(screen.getByRole("radio", { name: "Tài khoản khác" }));
    expect(
      screen.getByRole("button", { name: "Xác nhận rút tiền" }),
    ).toBeDisabled();
    fillBankDetails();
    confirm();
    await waitFor(() => expect(requestPayoutAction).toHaveBeenCalled());
    expect(vi.mocked(requestPayoutAction).mock.calls[0][1]).toEqual({
      amount: 500000,
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "NGUYEN VAN A",
    });
  });
});
