import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { AccountsPanel } from "./AccountsPanel";

afterEach(cleanup);

const stats = (accepted: bigint, refused: bigint) => ({
  status: "ok" as const,
  data: {
    weeks: [
      { week: "2026-12-14", newAccounts: 3n },
      { week: "2026-12-21", newAccounts: 1200n },
    ],
    personalisation: { accepted, refused, noAnswer: 77n },
  },
});

const text = () => screen.getByTestId("insights_accounts").textContent ?? "";

describe("AccountsPanel", () => {
  it("shows the rate from 20 answers on", () => {
    const { rerender } = render(
      <AccountsPanel result={stats(15n, 4n) as never} />,
    );
    for (const n of ["1,203", "15", "4", "77"]) expect(text()).toContain(n);
    expect(text()).not.toContain("%");
    expect(text()).toContain("Cần ít nhất 20 câu trả lời");
    expect(text()).toContain("Khách chưa có tài khoản không được tính");

    rerender(<AccountsPanel result={stats(15n, 5n) as never} />);
    expect(text()).toContain("75.0%");
    expect(text()).not.toContain("Cần ít nhất 20 câu trả lời");
  });

  it("an outage shows a message without numbers", () => {
    render(<AccountsPanel result={{ status: "unavailable" }} />);
    expect(text()).toContain("Tạm thời không có số liệu");
    expect(text()).not.toMatch(/\d/);
  });
});
