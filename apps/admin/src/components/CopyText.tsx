"use client";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";

export function CopyText({ text }: { text: string }) {
  const [status, setStatus] = useState("");

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setStatus("Đã sao chép");
    } catch {
      setStatus("Chưa sao chép được. Hãy chọn mã và sao chép.");
    }
  }

  return (
    <span className="flex flex-wrap items-center gap-2">
      <span className="select-all font-mono">{text}</span>
      <Button size="sm" variant="outline" onClick={copy}>
        Sao chép
      </Button>
      <output className="text-xs text-text-secondary">{status}</output>
    </span>
  );
}
