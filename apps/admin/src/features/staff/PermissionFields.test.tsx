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
