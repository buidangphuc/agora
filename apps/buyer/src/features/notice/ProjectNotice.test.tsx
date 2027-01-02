import { readFileSync } from "node:fs";
import { join } from "node:path";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import ProjectNoticePage from "@/app/(shop)/thong-bao-du-an/page";

import { ProjectNotice } from "./ProjectNotice";

afterEach(cleanup);

describe("Scenario: The project notice is one line with a link", () => {
  it("says what the site is and links to the full text", () => {
    render(<ProjectNotice />);
    const notice = screen.getByRole("note");
    expect(notice.textContent).toBe(
      "Đồ án học tập, phi thương mại. Xem chi tiết",
    );
    const link = screen.getByRole("link", { name: "Xem chi tiết" });
    expect(link).toHaveAttribute("href", "/thong-bao-du-an");
    expect(link.parentElement).toHaveClass("[&>a]:min-h-touch");
  });

  it("the consumer shell shows the notice and no longer holds the long text", () => {
    const shell = readFileSync(
      join(__dirname, "../../components/shell/ConsumerShell.tsx"),
      "utf8",
    );
    expect(shell).toMatch(/<ProjectNotice\b/);
    expect(shell).not.toContain("Tuyên bố đồ án");
  });
});

describe("Scenario: The full text is one tap away", () => {
  it("the notice page holds the whole statement", () => {
    const { container } = render(<ProjectNoticePage />);
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Tuyên bố đồ án & nghiên cứu kiến trúc",
      }),
    ).toBeInTheDocument();
    const text = (container.textContent ?? "").replace(/\s+/g, " ");
    expect(text).toContain(
      "Toàn bộ giao diện và các luồng trải nghiệm này được xây dựng hoàn toàn vì mục đích học tập, nghiên cứu kiến trúc Microservices gRPC, Event-Driven Kafka, CQRS & Saga Pattern (tham khảo từ các mô hình TMĐT phổ biến), phi thương mại và hoàn toàn không có ý định sao chép/clone thương hiệu.",
    );
  });
});
