import { setupUser } from "@/test/user";
import { ReturnRejectReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";
import { RejectReturnDialog } from "./RejectReturnDialog";

function open() {
  const onConfirm = vi.fn();
  render(
    <RejectReturnDialog
      isRunning={false}
      onClose={vi.fn()}
      onConfirm={onConfirm}
    />,
  );
  return onConfirm;
}

describe("RejectReturnDialog", () => {
  it("needs a reason", async () => {
    const onConfirm = open();
    const user = setupUser();
    await user.click(screen.getByTestId("return-reject-confirm"));
    expect(onConfirm).not.toHaveBeenCalled();
    expect(screen.getByRole("combobox")).toHaveAccessibleDescription(
      "Hãy chọn lý do từ chối.",
    );
    expect(await violations(screen.getByRole("dialog"))).toEqual([]);
    await user.selectOptions(
      screen.getByRole("combobox"),
      "hàng đã qua sử dụng",
    );
    await user.click(screen.getByTestId("return-reject-confirm"));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onConfirm).toHaveBeenCalledWith(ReturnRejectReason.GOODS_USED);
  });

  it("offers the five reasons", () => {
    open();
    expect(
      screen
        .getAllByRole("option")
        .slice(1)
        .map((o) => o.textContent),
    ).toEqual([
      "hàng không có vấn đề như đã báo",
      "hàng đã qua sử dụng",
      "chưa đủ thông tin để xác nhận",
      "hai bên đã thỏa thuận cách khác",
      "lý do khác",
    ]);
  });
});
