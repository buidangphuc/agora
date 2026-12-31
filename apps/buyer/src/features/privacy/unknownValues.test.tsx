import type { AlertType } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { AlertSubscriptions } from "../notification/AlertSubscriptions";
import { ConsentHistory } from "./ConsentHistory";

vi.mock("../notification/actions", () => ({
  removeAlertSubscriptionAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

describe("values that this build does not know", () => {
  it("shows an unknown consent purpose as unknown and not as its code", () => {
    render(
      <ConsentHistory
        records={[
          {
            purpose: "NEW_PURPOSE",
            granted: true,
            policyVersion: "1",
            createdAt: "",
          } as never,
        ]}
      />,
    );
    expect(screen.queryByText(/NEW_PURPOSE/)).toBeNull();
    expect(screen.getByText(/Không xác định/)).toBeTruthy();
  });

  it("shows an unknown alert type as unknown", () => {
    render(
      <AlertSubscriptions
        initial={[
          { id: "a1", listingId: "l1", type: 99 as AlertType, title: "Áo" },
        ]}
      />,
    );
    expect(screen.getByText(/Không xác định/)).toBeTruthy();
  });
});
