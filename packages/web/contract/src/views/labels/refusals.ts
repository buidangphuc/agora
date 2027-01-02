export type RefusalCase = { when: [string, string]; text: string };
export type RefusalText = string | (string | RefusalCase)[];
export type RefusalWords =
  | RefusalText
  | ({ all?: RefusalText } & Partial<
      Record<"buyer" | "seller" | "admin" | "shipping", RefusalText>
    >);
export type RefusalTable = Record<string, RefusalWords>;
