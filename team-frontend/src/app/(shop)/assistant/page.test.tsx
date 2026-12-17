import { render } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";

import AssistantPage from "./page";

const view = vi.hoisted(() => vi.fn((_props: { signedIn?: boolean }) => null));

vi.mock("@/features/assistant/AssistantChatView", () => ({
  AssistantChatView: (props: { signedIn?: boolean }) => view(props),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

describe("AssistantPage", () => {
  beforeEach(() => {
    view.mockClear();
  });

  it("tells the chat view a signed-in buyer is present so the thumbs can render", () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u-1",
      name: "buyer",
      scopes: ["ai:use"],
    } as unknown as ReturnType<typeof getPrincipal>);
    render(<AssistantPage />);
    expect(view).toHaveBeenCalledWith({ signedIn: true });
  });

  it("renders the chat view as signed out without a session", () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    render(<AssistantPage />);
    expect(view).toHaveBeenCalledWith({ signedIn: false });
  });
});
