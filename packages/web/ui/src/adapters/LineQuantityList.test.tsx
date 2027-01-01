import { setupUser } from "@fe-platform/config/test-user";
import { render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { violations } from "../testing/axe";
import { LineQuantityList, type QuantityLine } from "./LineQuantityList";

const limitText = (max: number) => `Tối đa ${max}`;

const lines: QuantityLine[] = [
  { id: "red", name: "Áo thun", note: "Đỏ", max: 2, value: 0 },
  { id: "blue", name: "Áo thun", note: "Xanh", max: 3, value: 0 },
  { id: "gone", name: "Quần", max: 0, value: 0 },
];

function Harness({ onChange }: { onChange: (id: string, n: number) => void }) {
  const [rows, setRows] = useState(lines);
  return (
    <LineQuantityList
      label="Sản phẩm trả"
      lines={rows}
      limitText={limitText}
      onChange={(id, value) => {
        onChange(id, value);
        setRows((old) => old.map((r) => (r.id === id ? { ...r, value } : r)));
      }}
    />
  );
}

describe("LineQuantityList", () => {
  it("names each row and its limit", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    const { container } = render(<Harness onChange={onChange} />);
    const list = screen.getByRole("list", { name: "Sản phẩm trả" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    const names = within(list)
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label"));
    expect(names).toHaveLength(4);
    expect(new Set(names).size).toBe(4);
    const fields = within(list).getAllByRole("spinbutton");
    expect(fields).toHaveLength(2);
    expect(fields[0]).toHaveAccessibleDescription("Tối đa 2");
    expect(fields[1]).toHaveAccessibleDescription("Tối đa 3");
    expect(rows[2]).toHaveTextContent("Tối đa 0");
    const up = screen.getByRole("button", {
      name: "Tăng số lượng Áo thun (Xanh)",
    });
    up.focus();
    await user.keyboard("{Enter}");
    expect(onChange.mock.calls).toEqual([["blue", 1]]);
    expect(await violations(container)).toEqual([]);
  });

  it("tells an empty row from 0", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <LineQuantityList
        label="Bán lại được"
        lines={["a", "b", "c"].map((id) => ({
          id,
          name: `Hàng ${id}`,
          max: 3,
          value: null,
        }))}
        limitText={limitText}
        onChange={onChange}
      />,
    );
    const [first] = screen.getAllByRole("spinbutton");
    expect(first).toHaveValue("");
    expect(first).not.toHaveAttribute("aria-valuenow");
    await user.type(first as HTMLElement, "0");
    await user.click(
      screen.getByRole("button", { name: "Tăng số lượng Hàng b" }),
    );
    await user.click(
      screen.getByRole("button", { name: "Giảm số lượng Hàng c" }),
    );
    expect(onChange.mock.calls).toEqual([
      ["a", 0],
      ["b", 1],
      ["c", 0],
    ]);
  });

  it.each([
    { max: 2, typed: 2 },
    { max: 0, typed: 0 },
  ])(
    "keeps a number above a limit of $max until it is lowered",
    async (row) => {
      const user = setupUser();
      const onChange = vi.fn();
      function Lowered() {
        const [value, setValue] = useState(3);
        return (
          <LineQuantityList
            label="Sản phẩm trả"
            lines={[{ id: "a", name: "Áo thun", max: row.max, value }]}
            limitText={limitText}
            onChange={(id, next) => {
              onChange(id, next);
              setValue(next);
            }}
          />
        );
      }
      const { container } = render(<Lowered />);
      const field = screen.getByRole("spinbutton");
      expect(field).toHaveValue("3");
      expect(field).toHaveAttribute("aria-invalid", "true");
      expect(await violations(container)).toEqual([]);
      await user.click(field);
      await user.tab();
      expect(onChange).not.toHaveBeenCalled();
      await user.clear(field);
      await user.type(field, String(row.typed));
      await user.tab();
      expect(onChange.mock.calls).toEqual([["a", row.typed]]);
    },
  );

  it("lowers a number above the limit by a step", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <LineQuantityList
        label="Sản phẩm trả"
        lines={[{ id: "a", name: "Áo thun", max: 2, value: 5 }]}
        limitText={limitText}
        onChange={onChange}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: "Giảm số lượng Áo thun" }),
    );
    expect(onChange.mock.calls).toEqual([["a", 2]]);
  });

  it("names the row that was emptied", async () => {
    const user = setupUser();
    const onClear = vi.fn();
    render(
      <LineQuantityList
        label="Sản phẩm trả"
        lines={[{ id: "a", name: "Áo thun", max: 2, value: 1 }]}
        limitText={limitText}
        onChange={vi.fn()}
        onClear={onClear}
      />,
    );
    await user.clear(screen.getByRole("spinbutton"));
    expect(onClear.mock.calls).toEqual([["a"]]);
  });

  it("wraps a long name in a narrow screen", () => {
    render(
      <LineQuantityList
        label="Sản phẩm trả"
        lines={[{ id: "a", name: "A".repeat(200), max: 1, value: 0 }]}
        limitText={limitText}
        onChange={vi.fn()}
      />,
    );
    const row = screen.getByRole("listitem");
    expect(row).toHaveClass("flex-wrap");
    expect(screen.getByText("A".repeat(200))).toHaveClass("break-words");
  });

  it("disables every picker of a disabled list", () => {
    render(
      <LineQuantityList
        label="Sản phẩm trả"
        lines={lines}
        limitText={limitText}
        disabled
        onChange={vi.fn()}
      />,
    );
    for (const field of screen.getAllByRole("spinbutton")) {
      expect(field).toBeDisabled();
    }
  });
});
