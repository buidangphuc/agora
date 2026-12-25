import { renderHook } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { useRouteRetry } from "./useRouteRetry";

const refresh = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh }) }));

it("a retry reads the server components again before it resets the boundary", () => {
  const reset = vi.fn();
  const { result } = renderHook(() => useRouteRetry(reset));
  result.current();
  expect(refresh).toHaveBeenCalledTimes(1);
  expect(reset).toHaveBeenCalledTimes(1);
  expect(refresh.mock.invocationCallOrder[0]).toBeLessThan(
    reset.mock.invocationCallOrder[0],
  );
});
