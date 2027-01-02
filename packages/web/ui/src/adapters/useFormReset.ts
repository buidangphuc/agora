"use client";

import { type RefObject, useEffect, useRef } from "react";

export function useFormReset(
  field: RefObject<
    HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement | null
  >,
  onReset: () => void,
) {
  const latest = useRef(onReset);
  latest.current = onReset;

  useEffect(() => {
    const form = field.current?.form;
    if (!form) return;
    const reset = () => latest.current();
    form.addEventListener("reset", reset);
    return () => form.removeEventListener("reset", reset);
  }, [field]);
}
