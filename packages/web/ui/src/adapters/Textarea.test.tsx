import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { Textarea } from "./Textarea";

const box = () => screen.getByRole<HTMLTextAreaElement>("textbox");

describe("Textarea", () => {
  it("counts and stops at the limit", () => {
    const onValueChange = vi.fn();
    render(
      <Textarea label="Ghi chú" limit={5} onValueChange={onValueChange} />,
    );
    expect(screen.getByText("0/5")).toBeInTheDocument();

    fireEvent.change(box(), { target: { value: "abcd" } });
    expect(screen.getByText("4/5")).toBeInTheDocument();

    fireEvent.change(box(), {
      target: { value: "abXYZcd", selectionStart: 5 },
    });
    expect(box()).toHaveValue("abXcd");
    expect(screen.getByText("5/5")).toBeInTheDocument();
    expect(onValueChange).toHaveBeenLastCalledWith("abXcd");
  });

  it("counts characters, and waits for the end of a composition", () => {
    render(<Textarea label="Ghi chú" limit={2} />);
    fireEvent.change(box(), { target: { value: "😀😀" } });
    expect(box()).toHaveValue("😀😀");

    fireEvent.compositionStart(box());
    fireEvent.change(box(), { target: { value: "😀😀a" } });
    expect(box()).toHaveValue("😀😀a");
    fireEvent.compositionEnd(box());
    expect(box()).toHaveValue("😀😀");
  });

  it("starts over when the form is reset", () => {
    render(
      <form aria-label="f">
        <Textarea label="Ghi chú" limit={9} defaultValue="ab" />
      </form>,
    );
    fireEvent.change(box(), { target: { value: "abcd" } });
    act(() => screen.getByRole<HTMLFormElement>("form").reset());
    expect(screen.getByText("2/9")).toBeInTheDocument();
  });

  it("shows help and error and marks the field invalid", () => {
    render(<Textarea label="Ghi chú" helperText="Nội bộ" error="Nhập đi" />);
    expect(box()).toHaveAttribute("aria-invalid", "true");
    expect(box()).toHaveAccessibleDescription("Nội bộ Nhập đi");
  });
});
