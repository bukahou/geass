/** 搜索词最长几个字, 与契约里 searchAll 的 q 一致 (keyword.test.ts 核对); 超过的后端回 400 */
export const KEYWORD_MAX = 200;

/** 输入框里的字 → 发出去的搜索词 */
export const keywordOf = (raw: string | null): string => (raw ?? "").trim().slice(0, KEYWORD_MAX);
