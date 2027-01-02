import { focusFirstError } from "@fe-platform/ui/adapters/focusFirstError";
import { useEffect, useRef, useState } from "react";

export function useFocusFirstError() {
  const formRef = useRef<HTMLFormElement>(null);
  const [failures, setFailures] = useState(0);
  useEffect(() => {
    if (failures > 0 && formRef.current) focusFirstError(formRef.current);
  }, [failures]);
  return { formRef, focusError: () => setFailures((n) => n + 1) };
}
