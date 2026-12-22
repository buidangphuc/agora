export class FakeJar {
  readonly store = new Map<string, string>();
  readonly deleted: string[] = [];
  readonly deletedWith: { name: string; path?: string; secure?: boolean }[] =
    [];
  secureProto: string | null = null;

  get = (name: string) => {
    const value = this.store.get(name);
    return value === undefined ? undefined : { name, value };
  };

  set = (name: string, value: string, _opts?: unknown) => {
    this.store.set(name, value);
  };

  delete = (
    arg: string | { name: string; path?: string; secure?: boolean },
  ) => {
    const cookie = typeof arg === "string" ? { name: arg } : arg;
    const { name } = cookie;
    this.deletedWith.push(cookie);
    this.deleted.push(name);
    this.store.delete(name);
  };

  headers = () => ({
    get: (n: string) => (n === "x-forwarded-proto" ? this.secureProto : null),
  });
}
