import { act, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { ConfirmDialog, type ConfirmDialogProps } from "./ConfirmDialog";
import { ToastProvider } from "./ToastProvider";

function Host({ onConfirm }: Pick<ConfirmDialogProps, "onConfirm">) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        open
      </button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Khóa tài khoản?"
        consequence="Người này không đăng nhập được nữa."
        facts={[{ label: "Tài khoản", value: "Shop A" }]}
        confirmText="Khóa tài khoản"
        tone="danger"
        onConfirm={onConfirm}
      >
        <label>
          Ghi chú
          <input />
        </label>
      </ConfirmDialog>
    </>
  );
}

function open() {
  const opener = screen.getByText("open");
  opener.focus();
  act(() => opener.click());
  return opener;
}

const confirmButton = () =>
  screen.getByRole("button", { name: /Khóa tài khoản/ });
const toasts = () => document.querySelectorAll("ol li");
const click = (element: HTMLElement) => act(async () => element.click());

describe("ConfirmDialog", () => {
  it("shows the title, consequence, facts and Hủy, and passes axe", async () => {
    render(<Host onConfirm={async () => ({ ok: true })} />);
    open();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Khóa tài khoản?");
    expect(dialog).toHaveTextContent("Người này không đăng nhập được nữa.");
    expect(dialog).toHaveTextContent("Tài khoản");
    expect(dialog).toHaveTextContent("Shop A");
    expect(screen.getByRole("button", { name: "Hủy" })).toBeEnabled();
    expect(await violations(document.body)).toEqual([]);
  });

  it("runs once, closes and gives the focus back", async () => {
    let finish = () => {};
    const onConfirm = vi.fn(
      () =>
        new Promise<{ ok: true }>((resolve) => {
          finish = () => resolve({ ok: true });
        }),
    );
    render(<Host onConfirm={onConfirm} />);
    const opener = open();
    const button = confirmButton();
    act(() => {
      button.click();
      button.click();
    });
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(button).toBeDisabled();
    expect(screen.getByRole("button", { name: "Hủy" })).toBeDisabled();
    expect(screen.getByLabelText("Ghi chú")).toBeDisabled();
    act(() => screen.getByRole("button", { name: "Đóng" }).click());
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await act(async () => finish());
    expect(screen.queryByRole("dialog")).toBeNull();
    await act(() => new Promise((resolve) => setTimeout(resolve, 0)));
    expect(opener).toHaveFocus();
  });

  it("stays open with the input after a failure or a throw", async () => {
    const onConfirm = vi
      .fn<ConfirmDialogProps["onConfirm"]>()
      .mockResolvedValueOnce({ ok: false, error: "Tài khoản đã bị khóa." })
      .mockRejectedValueOnce(new Error("secret"));
    render(
      <ToastProvider>
        <Host onConfirm={onConfirm} />
      </ToastProvider>,
    );
    open();
    const note = screen.getByLabelText<HTMLInputElement>("Ghi chú");
    note.value = "gian lận";
    await click(confirmButton());
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Tài khoản đã bị khóa.",
    );
    expect(note).toHaveValue("gian lận");
    expect(toasts()).toHaveLength(0);
    expect(await violations(document.body)).toEqual([]);
    await click(confirmButton());
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa nhận được kết quả. Vui lòng thử lại.",
    );
    expect(screen.getByRole("dialog")).not.toHaveTextContent("secret");
    expect(note).toHaveValue("gian lận");
    expect(confirmButton()).toBeEnabled();
    expect(toasts()).toHaveLength(0);
  });

  it("forgets the error when it is opened again", async () => {
    render(<Host onConfirm={async () => ({ ok: false, error: "Lỗi." })} />);
    open();
    await click(confirmButton());
    act(() => screen.getByRole("button", { name: "Hủy" }).click());
    open();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("does not confirm while the caller blocks it", () => {
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        isOpen
        onClose={() => {}}
        title="Hoàn tiền?"
        consequence="Không thể hoàn tác."
        confirmText="Hoàn tiền"
        disabled
        onConfirm={onConfirm}
      />,
    );
    expect(screen.getByRole("button", { name: "Hoàn tiền" })).toBeDisabled();
  });
});
