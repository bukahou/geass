/**
 * 登录的人首页主打位「今天自己那一份」记在本机: 今天取到过的, 再打开首页直接画出来, 不用等接口。
 *
 * ⭐ 主打位的第一张按人、按天挑 (后端按东京时间切天), 所以只认同一个账号、同一天的; 只留最近一份。
 * ⭐ 只记画主打位要用的公开资料。读出来缺了东西、格式旧了、或混进了私密类型: 当没有。
 * ⚠️ 它只是先画出来的一份, 每次照样取最新的。退出登录时清掉 (api/core/accountStorage)。
 */
import { FEATURED_TODAY_KEY } from "@/api/core/accountStorage";
import type { FeaturedItem, MediaCard } from "@/api/v2/generated/model";
import { videoDomain } from "@/components/browse/domains";
import { jstDay } from "@/components/me/format";

/** 存的形状变了就加一, 旧的当没有 */
const VERSION = 1;

interface Remembered {
  version: number;
  userId: string;
  /** 哪一天的 (东京时间, YYYY-MM-DD) */
  day: string;
  items: FeaturedItem[];
}

const text = (v: unknown) => typeof v === "string";
const filled = (v: unknown) => typeof v === "string" && v !== "";
const number = (v: unknown) => typeof v === "number" && Number.isFinite(v);
const optional = (check: (v: unknown) => boolean) => (v: unknown) => v === undefined || check(v);
const videoTypes: string[] = videoDomain.types.map((t) => t.mediaType);

/** 主打位画得到的字段, 各自该是什么样 */
const CARD_FIELDS: { [K in keyof MediaCard]?: (v: unknown) => boolean } = {
  mediaType: (v) => videoTypes.includes(v as string),
  mediaId: (v) => Number.isInteger(v) && (v as number) > 0,
  title: filled,
  coverUrl: text,
  backdropUrl: optional(text),
  description: optional(text),
  rating: optional(number),
  year: optional(number),
  totalEpisodes: optional(number),
  durationSeconds: optional(number),
  isCompleted: optional((v) => typeof v === "boolean"),
};
const cardFields = Object.keys(CARD_FIELDS) as (keyof MediaCard)[];

function isItem(v: unknown): v is FeaturedItem {
  const { kind, card } = (v ?? {}) as { kind?: unknown; card?: Record<string, unknown> };
  return (kind === "today" || kind === "recent") && !!card && cardFields.every((f) => CARD_FIELDS[f]?.(card[f]));
}

export function rememberFeatured(userId: string, items: FeaturedItem[], now: Date = new Date()) {
  const slim = items.map(({ kind, card }) => ({ kind, card: Object.fromEntries(cardFields.map((f) => [f, card[f]])) as unknown as MediaCard }));
  const value: Remembered = { version: VERSION, userId, day: jstDay(now), items: slim };
  try {
    if (slim.length === 0 || !slim.every(isItem)) localStorage.removeItem(FEATURED_TODAY_KEY);
    else localStorage.setItem(FEATURED_TODAY_KEY, JSON.stringify(value));
  } catch {
    // 存储被禁用或满了: 下次照常等接口
  }
}

export function recallFeatured(userId: string, now: Date = new Date()): FeaturedItem[] | null {
  try {
    const kept = JSON.parse(localStorage.getItem(FEATURED_TODAY_KEY) ?? "null") as Partial<Remembered> | null;
    if (kept?.version !== VERSION || kept.userId !== userId || kept.day !== jstDay(now)) return null;
    const { items } = kept;
    return Array.isArray(items) && items.length > 0 && items.every(isItem) ? items : null;
  } catch {
    return null;
  }
}
