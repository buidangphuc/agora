import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { MoneyField } from "./MoneyField";

const box = () => screen.getByRole<HTMLInputElement>("textbox");
const hidden = (container: HTMLElement) =>
  container.querySelector<HTMLInputElement>('input[type="hidden"]')?.value;

function type(value: string, caret = value.length, inputType = "insertText") {
  fireEvent.input(box(), {
    target: { value, selectionStart: caret },
    inputType,
  });
}

describe("MoneyField", () => {
  it("keeps the caret and submits a whole number", () => {
    const onValueChange = vi.fn();
    const { container } = render(
      <MoneyField
        label="Số tiền"
        name="amount"
        onValueChange={onValueChange}
      />,
    );
    type("1500000");
    expect(box()).toHaveValue("1.500.000");
    expect(box().selectionStart).toBe(9);
    expect(hidden(container)).toBe("1500000");
    expect(box()).toHaveAccessibleDescription("1.500.000đ");

    type("1.5700.000", 4);
    expect(box()).toHaveValue("15.700.000");
    expect(box().selectionStart).toBe(4);
    expect(hidden(container)).toBe("15700000");
    expect(onValueChange).toHaveBeenLastCalledWith(15700000);
  });

  it("deletes a digit when a separator is deleted", () => {
    render(<MoneyField label="Số tiền" defaultValue={1500} />);
    type("1500", 1, "deleteContentBackward");
    expect(box()).toHaveValue("500");
    type("1500");
    type("1500", 1, "deleteContentForward");
    expect(box()).toHaveValue("100");
  });

  it("drops the decimals of a pasted amount and takes no letters", () => {
    const { container } = render(<MoneyField label="Số tiền" name="a" />);
    type("1,500,000.00", 12, "insertFromPaste");
    expect(box()).toHaveValue("1.500.000");
    type("abc");
    expect(box()).toHaveValue("");
    expect(hidden(container)).toBe("");
  });

  it("follows a controlled value and a form reset", () => {
    const view = render(<MoneyField label="Số tiền" value={2000} />);
    expect(box()).toHaveValue("2.000");
    view.rerender(<MoneyField label="Số tiền" value={null} />);
    expect(box()).toHaveValue("");
    view.unmount();

    render(
      <form aria-label="f">
        <MoneyField label="Số tiền" defaultValue={10} />
      </form>,
    );
    type("999");
    act(() => screen.getByRole<HTMLFormElement>("form").reset());
    expect(box()).toHaveValue("10");
  });
});
