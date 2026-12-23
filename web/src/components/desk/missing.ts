/**
 * 响应里的 missing (没取到的是哪几块) 怎么说、怎么数 —— 纯函数, 组件见 MissingNote。
 *
 * ⭐ 哪一块算没取到由后端说, 前端只翻成一句话。
 */
import type { MediaType, MissingPart } from "@/api/v2/generated/model";

type Say = (key: "types" | "items" | "actresses" | "collections" | "unspecified", values?: Record<string, string | number>) => string;

const sum = (parts: MissingPart[]) => parts.reduce((n, p) => n + (p.count ?? 0), 0);

/** 一句一种: 「电影、剧集没取到」「有 2 部没取到」…… 不认识的种类 (后端比页面新) 按「有一部分没取到」说。 */
export function missingPhrases(parts: MissingPart[], typeLabel: (mt: MediaType) => string, say: Say): string[] {
  const types = parts.filter((p) => p.kind === "mediaType" && p.mediaType);
  const items = parts.filter((p) => p.kind === "items");
  const collections = parts.filter((p) => p.kind === "collections");
  const actresses = parts.some((p) => p.kind === "actresses");
  const known = types.length + items.length + collections.length + parts.filter((p) => p.kind === "actresses").length;
  return [
    types.length > 0 && say("types", { types: types.map((p) => typeLabel(p.mediaType!)).join("、") }),
    items.length > 0 && say("items", { n: sum(items) }),
    actresses && say("actresses"),
    collections.length > 0 && say("collections", { n: sum(collections) }),
    known < parts.length && say("unspecified"),
  ].filter((x): x is string => !!x);
}

/** 列出来的 shown 个加上没取到的, 一共几个; 有一块说不出几个 (整类没取到) 时 undefined —— ⛔ 不显示一个不准的数。 */
export function countWithMissing(shown: number, parts: MissingPart[] | undefined): number | undefined {
  if (parts?.some((p) => p.count === undefined)) return undefined;
  return shown + sum(parts ?? []);
}
