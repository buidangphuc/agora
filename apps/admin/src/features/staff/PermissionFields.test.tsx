import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";

import { STAFF_PERMISSIONS } from "@/domain/staffPermissions";

import { PermissionFields } from "./PermissionFields";

afterEach(cleanup);

function Form() {
  const [selected, setSelected] = useState<string[]>([]);
  return (
    <>
      <PermissionFields
        permissions={STAFF_PERMISSIONS}
        selected={selected}
        onChange={setSelected}
      />
      <output>{selected.join(" ")}</output>
    </>
  );
}

describe("PermissionFields", () => {
  it("ticks kyc.view along and asks before kyc.open_document", () => {
    render(<Form />);
    fireEvent.click(screen.getByLabelText("Mở tài liệu xác minh (nhạy cảm)"));
    expect(screen.getByRole("status", { hidden: true })).toBeEmptyDOMElement();
    fireEvent.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "kyc.open_document kyc.view",
    );
  });

  it("ticks payment.view along and asks before payment.refund", () => {
    render(<Form />);
    fireEvent.click(screen.getByLabelText("Hoàn tiền thanh toán (nhạy cảm)"));
    expect(screen.getByRole("status", { hidden: true })).toBeEmptyDOMElement();
    fireEvent.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "payment.refund payment.view",
    );
  });

  it("ticks wallet.view along and asks before wallet.adjust", () => {
    render(<Form />);
    fireEvent.click(
      screen.getByLabelText("Điều chỉnh ví người bán (nhạy cảm)"),
    );
    expect(screen.getByRole("status", { hidden: true })).toBeEmptyDOMElement();
    fireEvent.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "wallet.adjust wallet.view",
    );
  });

  it("marks dispute.decide as sensitive under customer care", () => {
    render(<Form />);
    expect(screen.getByText("Chăm sóc khách hàng")).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText("Phán quyết khiếu nại (nhạy cảm)"));
    fireEvent.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "dispute.decide dispute.view",
    );
    expect(screen.getByLabelText("Xem khiếu nại")).toBeInTheDocument();
  });

  it("ticks review.view along with review.hide", () => {
    render(<Form />);
    fireEvent.click(screen.getByLabelText("Ẩn và hiện đánh giá"));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "review.hide review.view",
    );
  });

  it("ticks return.view along and asks before return.decide", () => {
    render(<Form />);
    fireEvent.click(screen.getByLabelText("Quyết định trả hàng (nhạy cảm)"));
    expect(screen.getByRole("status", { hidden: true })).toBeEmptyDOMElement();
    fireEvent.click(screen.getByRole("button", { name: "Cấp quyền" }));
    expect(screen.getByRole("status", { hidden: true })).toHaveTextContent(
      "return.decide return.view",
    );
  });
});
