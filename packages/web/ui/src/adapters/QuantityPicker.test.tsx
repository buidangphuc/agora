import { render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { setupUser } from "@fe-platform/config/test-user";
import { QuantityPicker } from "./QuantityPicker";

describe("QuantityPicker", () => {
  it("respects its bounds: increment disabled at max, typing clamps, decrement stays enabled", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <QuantityPicker min={1} max={3} defaultValue={3} onChange={onChange} />,
    );
    const input = screen.getByRole("spinbutton", { name: "Số lượng" });
    expect(input).toHaveValue("3");
    expect(
      screen.getByRole("button", { name: "Tăng số lượng" }),
    ).toBeDisabled();
    expect(screen.getByRole("button", { name: "Giảm số lượng" })).toBeEnabled();

    await user.clear(input);
    await user.type(input, "5");
    expect(input).toHaveValue("3");
    expect(input).toHaveAttribute("aria-valuenow", "3");
    expect(screen.getByRole("button", { name: "Giảm số lượng" })).toBeEnabled();
  });

  it("decrement disables at min and steppers move by step", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <QuantityPicker
        min={1}
        max={10}
        step={2}
        defaultValue={3}
        onChange={onChange}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Giảm số lượng" }));
    expect(onChange).toHaveBeenLastCalledWith(1);
    expect(
      screen.getByRole("button", { name: "Giảm số lượng" }),
    ).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Tăng số lượng" }));
    expect(onChange).toHaveBeenLastCalledWith(3);
  });

  it("clamps up to min on blur when the typed value is below it", async () => {
    const user = setupUser();
    render(<QuantityPicker min={5} max={20} defaultValue={8} />);
    const input = screen.getByRole("spinbutton");
    await user.clear(input);
    await user.type(input, "2");
    await user.tab();
    expect(input).toHaveValue("5");
  });

  it("lets multi-digit values be typed when the first digit is below min", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <QuantityPicker min={5} max={50} defaultValue={5} onChange={onChange} />,
    );
    const input = screen.getByRole("spinbutton");
    await user.clear(input);
    await user.type(input, "12");
    await user.tab();
    expect(input).toHaveValue("12");
    expect(onChange).toHaveBeenLastCalledWith(12);
  });

  it("ArrowUp / ArrowDown step the value", async () => {
    const user = setupUser();
    render(<QuantityPicker min={1} max={5} defaultValue={2} />);
    const input = screen.getByRole("spinbutton");
    input.focus();
    await user.keyboard("{ArrowUp}");
    expect(input).toHaveValue("3");
    await user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}");
    expect(input).toHaveValue("1");
  });

  it("works controlled", async () => {
    const user = setupUser();
    function Harness() {
      const [v, setV] = useState(1);
      return <QuantityPicker value={v} max={4} onChange={setV} />;
    }
    render(<Harness />);
    await user.click(screen.getByRole("button", { name: "Tăng số lượng" }));
    expect(screen.getByRole("spinbutton")).toHaveValue("2");
  });

  it("disabled is announced and inert", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(<QuantityPicker disabled defaultValue={2} onChange={onChange} />);
    const input = screen.getByRole("spinbutton");
    expect(input).toBeDisabled();
    expect(input).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("button", { name: "Tăng số lượng" }),
    ).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Tăng số lượng" }));
    expect(onChange).not.toHaveBeenCalled();
  });

  it("reports the first number", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(
      <>
        <QuantityPicker value={null} min={0} max={3} onChange={onChange} />
        <QuantityPicker
          value={null}
          min={0}
          max={3}
          itemName="hàng hai"
          describedBy="limit"
          onChange={onChange}
        />
        <QuantityPicker
          value={null}
          min={0}
          max={3}
          itemName="hàng ba"
          onChange={onChange}
        />
        <p id="limit">Tối đa 3</p>
      </>,
    );
    const [first, second] = screen.getAllByRole("spinbutton");
    expect(first).toHaveValue("");
    expect(first).not.toHaveAttribute("aria-valuenow");
    expect(second).toHaveAccessibleDescription("Tối đa 3");
    await user.type(first as HTMLElement, "0");
    expect(onChange.mock.calls).toEqual([[0]]);
    await user.click(
      screen.getByRole("button", { name: "Tăng số lượng hàng hai" }),
    );
    await user.click(
      screen.getByRole("button", { name: "Giảm số lượng hàng ba" }),
    );
    expect(onChange.mock.calls).toEqual([[0], [1], [0]]);
  });

  it("keeps an empty field empty when it is left", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    render(<QuantityPicker value={null} min={0} max={3} onChange={onChange} />);
    await user.click(screen.getByRole("spinbutton"));
    await user.tab();
    expect(screen.getByRole("spinbutton")).toHaveValue("");
    expect(onChange).not.toHaveBeenCalled();
  });

  it("does not turn a cleared number of an empty field into the lowest one", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    function Harness() {
      const [v, setV] = useState<number | null>(null);
      return (
        <QuantityPicker
          value={v}
          min={0}
          max={3}
          onChange={(next) => {
            onChange(next);
            setV(next);
          }}
        />
      );
    }
    render(<Harness />);
    const input = screen.getByRole("spinbutton");
    await user.type(input, "2");
    await user.clear(input);
    await user.tab();
    expect(input).toHaveValue("2");
    expect(onChange.mock.calls).toEqual([[2]]);
  });

  it("reports an emptied field and leaves it empty", async () => {
    const user = setupUser();
    const onChange = vi.fn();
    const onClear = vi.fn();
    function Harness() {
      const [v, setV] = useState<number | null>(null);
      return (
        <QuantityPicker
          value={v}
          min={0}
          max={3}
          onChange={(next) => {
            onChange(next);
            setV(next);
          }}
          onClear={() => {
            onClear();
            setV(null);
          }}
        />
      );
    }
    render(<Harness />);
    const input = screen.getByRole("spinbutton");
    await user.type(input, "2");
    await user.clear(input);
    await user.tab();
    expect(input).toHaveValue("");
    expect(input).not.toHaveAttribute("aria-valuenow");
    expect(onChange.mock.calls).toEqual([[2]]);
    expect(onClear).toHaveBeenCalledTimes(1);
  });
});
