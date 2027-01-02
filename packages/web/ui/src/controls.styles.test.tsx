import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Button, type ButtonProps } from "./Button";
import { Input } from "./Input";
import { NativeSelect } from "./NativeSelect";
import { Select } from "./Select";
import { FormItem } from "./adapters/FormItem";
import { RadioGroup } from "./adapters/Radio";
import { compiledStyle } from "./testing/compiledStyle";

const PAINT = ["color", "background-color", "border-color", "opacity"];
const variants = ["primary", "secondary", "ghost", "danger"] as const;
const options = [{ value: "a", label: "A" }];

function button(props: ButtonProps) {
  const { unmount, container } = render(<Button {...props}>Lưu</Button>);
  return { element: container.querySelector("button") as Element, unmount };
}

describe("disabled Button on compiled CSS", () => {
  for (const variant of variants) {
    it(`${variant} is faded and loses its hover`, async () => {
      const enabled = button({ variant });
      const resting = await compiledStyle(enabled.element);
      const hovered = await compiledStyle(enabled.element, { hover: true });
      expect(resting.get("opacity")).toBeUndefined();
      expect(hovered.get("background-color")).not.toBe(
        resting.get("background-color"),
      );
      enabled.unmount();

      for (const props of [{ disabled: true }, { loading: true }]) {
        const off = button({ variant, ...props });
        const idle = await compiledStyle(off.element);
        const over = await compiledStyle(off.element, { hover: true });
        expect(idle.get("opacity")).toBe("0.5");
        expect(idle.get("cursor")).toBe("not-allowed");
        for (const property of PAINT) {
          expect(over.get(property)).toBe(idle.get(property));
          expect(idle.all(property).length).toBeLessThanOrEqual(1);
        }
        off.unmount();
      }
    });
  }
});

const fields = {
  Input: (props: { errorText?: string; disabled?: boolean }) => (
    <Input label="Tên" {...props} />
  ),
  NativeSelect: (props: { errorText?: string; disabled?: boolean }) => (
    <NativeSelect label="Tên" options={options} {...props} />
  ),
  Select: (props: { errorText?: string; disabled?: boolean }) => (
    <Select label="Tên" options={options} {...props} />
  ),
};

describe("field states on compiled CSS", () => {
  for (const [name, Field] of Object.entries(fields)) {
    const style = async (props: { errorText?: string; disabled?: boolean }) => {
      const { container, unmount } = render(<Field {...props} />);
      const found = await compiledStyle(
        container.querySelector("input, select, button") as Element,
      );
      unmount();
      for (const property of PAINT) {
        expect(found.all(property).length).toBeLessThanOrEqual(1);
      }
      return found;
    };

    it(`${name} has a red border only when invalid`, async () => {
      expect((await style({})).get("border-color")).toContain(
        "--color-border-strong",
      );
      for (const disabled of [false, true]) {
        const invalid = await style({ errorText: "Sai", disabled });
        expect(invalid.get("border-color")).toContain("--color-border-danger");
      }
    });

    it(`${name} looks disabled when disabled`, async () => {
      const off = await style({ disabled: true });
      expect(off.get("color")).toContain("--color-text-disabled");
      expect(off.get("background-color")).toContain("--color-surface-muted");
      const on = await style({});
      expect(on.get("color")).toContain("--color-text-primary");
      expect(on.get("background-color")).toContain("--color-surface-card");
    });
  }
});

describe("one label style", () => {
  it("is shared by Input, NativeSelect, FormItem and the Radio legend", async () => {
    render(
      <>
        <Input label="Ô nhập" />
        <NativeSelect label="Ô chọn" options={options} />
        <FormItem label="Mục">
          <input />
        </FormItem>
        <FormItem label="Nhóm" group>
          <div />
        </FormItem>
        <RadioGroup legend="Chọn một" options={options} />
      </>,
    );
    for (const text of ["Ô nhập", "Ô chọn", "Mục", "Nhóm", "Chọn một"]) {
      const style = await compiledStyle(screen.getByText(text));
      expect([text, style.get("font-size"), style.get("font-weight")]).toEqual([
        text,
        "0.875rem",
        "600",
      ]);
    }
  });
});
