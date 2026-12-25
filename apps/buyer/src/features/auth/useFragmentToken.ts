"use client";

import { useEffect, useState } from "react";

function cleanAddress(): string {
  return window.location.pathname + window.location.search;
}

export function useFragmentToken(
  resetOutcome: (outcome: null) => void,
): string | null {
  const [token, setToken] = useState<string | null>(null);

  useEffect(() => {
    function takeToken() {
      const { hash } = window.location;
      if (hash) {
        window.history.replaceState(window.history.state, "", cleanAddress());
      }
      const found = new URLSearchParams(hash.slice(1)).get("token");
      setToken((prev) => found || (prev ?? ""));
      if (found) resetOutcome(null);
    }
    takeToken();
    window.addEventListener("hashchange", takeToken);
    return () => window.removeEventListener("hashchange", takeToken);
  }, [resetOutcome]);

  useEffect(() => {
    if (token) window.history.replaceState(null, "", cleanAddress());
  }, [token]);

  return token;
}
