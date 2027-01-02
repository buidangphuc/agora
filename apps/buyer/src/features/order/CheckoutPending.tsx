"use client";

import {
  type ReactNode,
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
} from "react";

interface CheckoutPendingValue {
  /** True from the moment "Đặt hàng" is activated until it fails (stays true after success). */
  pending: boolean;
  setPending: (next: boolean) => void;
  /** True once the order is placed, while the next page loads. */
  placed: boolean;
  setPlaced: () => void;
}

const CheckoutPendingContext = createContext<CheckoutPendingValue>({
  pending: false,
  setPending: () => {},
  placed: false,
  setPlaced: () => {},
});

/** Shares the place-order pending flag with the Stepper and Back links. */
export function CheckoutPendingProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<"idle" | "placing" | "placed">("idle");
  const setPending = useCallback(
    (next: boolean) => setStatus(next ? "placing" : "idle"),
    [],
  );
  const setPlaced = useCallback(() => setStatus("placed"), []);
  const value = useMemo(
    () => ({
      pending: status !== "idle",
      setPending,
      placed: status === "placed",
      setPlaced,
    }),
    [status, setPending, setPlaced],
  );
  return (
    <CheckoutPendingContext.Provider value={value}>
      {children}
    </CheckoutPendingContext.Provider>
  );
}

export function useCheckoutPending(): CheckoutPendingValue {
  return useContext(CheckoutPendingContext);
}
