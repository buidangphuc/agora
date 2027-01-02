import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ReasonField } from "./ReasonField";

const codes = [
  { value: "SPAM", label: "Spam hoặc quảng cáo" },
  { value: "OTHER", label: "Khác" },
];
const select = () => screen.getByRole("combobox", { name: /Lý do/ });
const note = () => screen.getByRole<HTMLTextAreaElement>("textbox");
const form = () => screen.getByRole<HTMLFormElement>("form");

describe("ReasonField", () => {
  it("requires a note for OTHER", () => {
    render(
      <form aria-label="f">
        <ReasonField codes={codes} />
      </form>,
    );
    expect(form().checkValidity()).toBe(false);
    fireEvent.change(select(), { target: { value: "SPAM" } });
    expect(form().checkValidity()).toBe(true);
    expect(note()).not.toBeRequired();

    fireEvent.change(select(), { target: { value: "OTHER" } });
    expect(note()).toBeRequired();
    expect(form().checkValidity()).toBe(false);
    fireEvent.change(note(), { target: { value: "   " } });
    expect(form().checkValidity()).toBe(false);
    fireEvent.change(note(), { target: { value: "Lý do riêng" } });
    expect(form().checkValidity()).toBe(true);
    expect(new FormData(form()).get("reason")).toBe("OTHER");
    expect(new FormData(form()).get("note")).toBe("Lý do riêng");
  });

  it("reports code and note, and takes another code as the free one", () => {
    const onValueChange = vi.fn();
    render(
      <ReasonField
        codes={[{ value: "7", label: "Khác" }]}
        otherValue="7"
        onValueChange={onValueChange}
      />,
    );
    fireEvent.change(select(), { target: { value: "7" } });
    fireEvent.change(note(), { target: { value: "x" } });
    expect(onValueChange).toHaveBeenLastCalledWith({ code: "7", note: "x" });
    expect(note()).toBeRequired();
  });
});
