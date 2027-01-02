import { components } from "@fe-platform/tokens";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { violations } from "../testing/axe";
import { StatusTag } from "./StatusTag";

const classes = (text: string) => screen.getByText(text).className;

describe("StatusTag", () => {
  it("one meaning has one tone", async () => {
    const { container } = render(
      <>
        <StatusTag meaning="waiting">Chờ người bán</StatusTag>
        <StatusTag meaning="waiting">Chờ thanh toán</StatusTag>
        <StatusTag meaning="running">Đang giao</StatusTag>
        <StatusTag meaning="done">Đã giao</StatusTag>
        <StatusTag meaning="refused">Đã từ chối</StatusTag>
        <StatusTag meaning="stopped">Đã hủy</StatusTag>
      </>,
    );
    expect(classes("Chờ người bán")).toBe(classes("Chờ thanh toán"));
    for (const [text, tone] of [
      ["Chờ người bán", "warning"],
      ["Đang giao", "info"],
      ["Đã giao", "success"],
      ["Đã từ chối", "danger"],
      ["Đã hủy", "neutral"],
    ] as const) {
      expect(screen.getByText(text)).toHaveClass(
        ...components.tone[tone].split(" "),
      );
    }
    expect(await violations(container)).toEqual([]);
  });
});
