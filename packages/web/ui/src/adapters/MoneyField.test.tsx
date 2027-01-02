import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { MoneyField } from "./MoneyField";

const box = () => screen.getByRole<HTMLInputElement>("textbox");
const paste = (text: string, start = 0, end = box().value.length) => {
  box().setSelectionRange(start, end);
  fireEvent.paste(box(), { clipboardData: { getData: () => text } });
};
const drop = (text: string, start = 0, end = 0) => {
  box().setSelectionRange(start, end);
  fireEvent.drop(box(), { dataTransfer: { getData: () => text } });
};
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
    paste("1,500,000.00");
    expect(box()).toHaveValue("1.500.000");
    type("abc");
    expect(box()).toHaveValue("");
    expect(hidden(container)).toBe("");
  });

  it("normalises only the pasted text when part of the amount is replaced", () => {
    const { container } = render(
      <MoneyField label="Số tiền" name="a" defaultValue={100000} />,
    );
    paste("50", 4, 7);
    expect(box()).toHaveValue("10.050");
    expect(box().selectionStart).toBe(6);
    expect(hidden(container)).toBe("10050");
    paste(" 2.000,50 ₫ ");
    expect(box()).toHaveValue("2.000");
  });

  it("takes a dropped amount without its decimals", () => {
    const { container } = render(
      <MoneyField label="Số tiền" name="a" defaultValue={7} />,
    );
    drop("100.000,50đ");
    expect(box()).toHaveValue("100.000");
    expect(hidden(container)).toBe("100000");
  });

  it.each(["-50.000", "1,5 triệu", "1e6", "12345678901234567"])(
    "keeps the old amount when %s is pasted or dropped",
    (text) => {
      const onValueChange = vi.fn();
      render(
        <MoneyField
          label="Số tiền"
          defaultValue={2000}
          onValueChange={onValueChange}
        />,
      );
      paste(text);
      drop(text);
      expect(box()).toHaveValue("2.000");
      expect(onValueChange).not.toHaveBeenCalled();
    },
  );

  it("keeps the old amount when typing passes 15 digits", () => {
    render(<MoneyField label="Số tiền" defaultValue={123456789012345} />);
    type("9123.456.789.012.345", 1);
    expect(box()).toHaveValue("123.456.789.012.345");
  });

  it("changes nothing on a paste into a read only field", () => {
    render(<MoneyField label="Số tiền" value={2000} readOnly />);
    paste("5");
    expect(box()).toHaveValue("2.000");
  });

  it.each([-5000, 1e21, 1.5, Number.NaN])(
    "does not draw %s as another amount",
    (value) => {
      const { container } = render(
        <MoneyField label="Số tiền" name="a" value={value} />,
      );
      expect(box()).toHaveValue("");
      expect(hidden(container)).toBe("");
    },
  );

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
