import { vi } from "vitest";

export class FakeXhr {
  static sent: FakeXhr[] = [];
  static answers: (number | "error" | "hold")[] = [];

  method = "";
  url = "";
  headers: Record<string, string> = {};
  body: unknown;
  status = 0;
  timeout = 0;
  upload: { onprogress: ((e: ProgressEvent) => void) | null } = {
    onprogress: null,
  };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  ontimeout: (() => void) | null = null;

  open(method: string, url: string) {
    this.method = method;
    this.url = url;
  }

  setRequestHeader(name: string, value: string) {
    this.headers[name] = value;
  }

  send(body: unknown) {
    this.body = body;
    FakeXhr.sent.push(this);
    const answer = FakeXhr.answers.shift() ?? 200;
    if (answer === "hold") return;
    queueMicrotask(() => {
      if (answer === "error") return this.onerror?.();
      this.status = answer;
      this.onload?.();
    });
  }
}

export function stubXhr(...answers: (number | "error" | "hold")[]) {
  FakeXhr.sent = [];
  FakeXhr.answers = answers;
  vi.stubGlobal("XMLHttpRequest", FakeXhr);
  return FakeXhr;
}
