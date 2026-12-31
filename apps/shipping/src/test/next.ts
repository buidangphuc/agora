import { vi } from "vitest";

export class FakeJar {
  store = new Map<string, string>();
  requestHeaders = new Map<string, string>();

  get = (name: string) => {
    const value = this.store.get(name);
    return value === undefined ? undefined : { name, value };
  };
  set = (name: string, value: string) => {
    this.store.set(name, value);
  };
  delete = (cookie: string | { name: string }) => {
    this.store.delete(typeof cookie === "string" ? cookie : cookie.name);
  };
  headers = () => new Headers([...this.requestHeaders]);
  reset = () => {
    this.store.clear();
    this.requestHeaders.clear();
  };
}

export const redirect = vi.fn((to: string): never => {
  throw new Error(`NEXT_REDIRECT:${to}`);
});

export const notFound = vi.fn((): never => {
  throw new Error("NEXT_NOT_FOUND");
});

export function token(scopes: string[], sub = "staff-1"): string {
  const part = (value: unknown) =>
    Buffer.from(JSON.stringify(value)).toString("base64url");
  const exp = Math.floor(Date.now() / 1000) + 3600;
  return `${part({ alg: "none" })}.${part({ sub, name: "An", scopes, exp })}.sig`;
}
