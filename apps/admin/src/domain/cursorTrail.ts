type Raw = Record<string, string | string[] | undefined>;

export type Trail = Pick<Raw, "back" | "page">;

export const trailOf = (sp: Raw): Trail => ({ back: sp.back, page: sp.page });
