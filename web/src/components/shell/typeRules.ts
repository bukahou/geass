/**
 * 各类作品能不能收藏 / 追、记不记观看历史 —— 都由后端说 (/browse/library 的各段), ⛔ 前端不另抄类型清单。
 * 后端没答上来的那一条字段缺失: 当成「不知道」, 不当成「不能」。
 */
import type { ContentDomain, LibrarySection, MediaType } from "@/api/v2/generated/model";

export type TypeRule = "canFavorite" | "canFollow" | "recordsHistory";

/** 这个领域里符合这一条的类型 (顺序照后端给的); null = 这一条没答上来 */
export function typesWith(sections: LibrarySection[], rule: TypeRule, domain: ContentDomain): MediaType[] | null {
  const known = sections.filter((x) => x.domain === domain && x[rule] !== undefined);
  return known.length ? known.filter((x) => x[rule]).map((x) => x.mediaType) : null;
}
