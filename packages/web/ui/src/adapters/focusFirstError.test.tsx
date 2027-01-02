import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { focusFirstError } from "./focusFirstError";

const form = () => screen.getByRole<HTMLFormElement>("form");

describe("focusFirstError", () => {
  it("focuses the first invalid field", () => {
    render(
      <form aria-label="f">
        <input aria-label="ok" />
        <input aria-label="first" aria-invalid="true" />
        <input aria-label="second" aria-invalid="true" />
      </form>,
    );
    expect(focusFirstError(form())).toBe(true);
    expect(screen.getByLabelText("first")).toHaveFocus();
  });

  it("counts a field that the browser refuses", () => {
    render(
      <form aria-label="f">
        <select aria-label="pick" required>
          <option value="">-</option>
        </select>
        <input aria-label="later" aria-invalid="true" />
      </form>,
    );
    focusFirstError(form());
    expect(screen.getByLabelText("pick")).toHaveFocus();
  });

  it("goes into an invalid group", () => {
    render(
      <form aria-label="f">
        <fieldset aria-invalid="true">
          <input type="radio" aria-label="one" />
        </fieldset>
      </form>,
    );
    focusFirstError(form());
    expect(screen.getByLabelText("one")).toHaveFocus();
  });

  it("leaves the focus when every field is right", () => {
    render(
      <form aria-label="f">
        <input aria-label="ok" aria-invalid="false" />
      </form>,
    );
    expect(focusFirstError(form())).toBe(false);
    expect(document.body).toHaveFocus();
  });
});
