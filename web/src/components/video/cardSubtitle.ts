/**
 * 卡片副文案与封面角标 —— 按设计稿 (整站验收, 用户 2026-10-11 裁定照设计稿)。
 *
 *   动漫 / 剧集   全 12 集 · 2026                连载中: 「更新至 8 集」强调色
 *   电影          2016 · 106 分钟
 *   专辑          许嵩 · 2019
 *   音声          作者 · 32 分钟
 *   其余 (AV …)   2023 · 162 分钟 [· 12 集]
 *
 *   封面角标:     ★ 评分 / N 集 / 时长 (h:mm:ss), 有哪个用哪个
 *   ⭐ 评分在角标上, 海报卡片的副文案就不再写一遍; 只有一行字、没有角标的地方 (cardSubtitle) 才带上评分。
 *
 * ⭐ 这是【展示格式】(把卡片上已有的字段排成一行), 不是业务判断, 所以在前端。
 * ⛔ 不写"昨天加入"这种相对时间: 卡片上【没有】入库时间字段, 编一个就是假的。
 */
import type { MediaCard } from "@/api/v2/generated/model";

type Translate = (key: string, values?: Record<string, string | number>) => string;

/** 一段副文案; hl = 琥珀高亮 (只给「更新至 N 集」这种正在进行的事) */
export interface SubtitlePart {
  text: string;
  hl?: boolean;
}

const minutes = (s: number | undefined, t: Translate) => (s && s > 0 ? t("minutes", { n: Math.round(s / 60) }) : null);

export function cardSubtitleParts(card: MediaCard, t: Translate, withRating = false): SubtitlePart[] {
  const p: (SubtitlePart | null)[] = [];
  const txt = (v: string | number | null | undefined) => (v === null || v === undefined || v === "" ? null : { text: String(v) });
  switch (card.mediaType) {
    case "anime":
    case "drama":
      if (card.totalEpisodes)
        p.push(card.isCompleted ? { text: t("episodes.completed", { n: card.totalEpisodes }) } : { text: t("episodes.updating", { n: card.totalEpisodes }), hl: true });
      p.push(txt(card.year));
      break;
    case "movie":
      p.push(txt(card.year), txt(minutes(card.durationSeconds, t)));
      break;
    case "album":
    case "song":
      // ⚠️ 专辑 / 歌曲的 totalEpisodes 是曲目数, 不是「集」—— 只写歌手 · 年份
      p.push(txt(card.artist), txt(card.year));
      break;
    case "voice":
      p.push(txt(card.author), txt(minutes(card.durationSeconds, t)));
      break;
    default:
      p.push(txt(card.year), txt(minutes(card.durationSeconds, t)));
      if (card.totalEpisodes && card.totalEpisodes > 1) p.push({ text: t("episodes.total", { n: card.totalEpisodes }) });
  }
  if (withRating && card.rating) p.push({ text: `★ ${card.rating.toFixed(1)}` });
  return p.filter((x): x is SubtitlePart => x !== null);
}

/**
 * 「最新发布」顺序下的副文案: 发布日放在【第一段】(代替年份), 其余照常。
 *
 * ⭐ 为什么放第一段: 窄屏卡片只有 100px 宽, 副文案会截断 —— 按发布日排的列表里, 日期是读懂顺序的唯一依据,
 *   ⛔ 不能被集数、评分挤掉 (用户 2026-11-09 裁定, 设计稿「最新发布」)。
 * ⭐ 日期原样显示后端给的串: 专辑 / 歌曲只知到年或月时就是 '2006' / '2006-03' —— ⛔ 不补成完整日期。
 * 没有发布日的写「日期未知」(这一段在列表末尾, 见 releasedDivider)。
 */
export function releasedSubtitleParts(card: MediaCard, t: Translate): SubtitlePart[] {
  return [{ text: card.releaseDate ?? t("dateUnknown") }, ...cardSubtitleParts({ ...card, year: undefined }, t)];
}

/**
 * 「最新发布」列表里, 第一部没有发布日的作品前面插一行分隔 (用户 2026-11-09 裁定 D7)。
 * 后端把发布日未知的排在最后, 所以分界只会出现一次。返回 undefined = 这里不插。
 */
export function releasedDivider(prev: MediaCard | undefined, card: MediaCard, t: Translate): string | undefined {
  if (card.releaseDate) return undefined;
  return prev === undefined || prev.releaseDate ? t("dateUnknownDivider") : undefined;
}

/** 纯文本版 (列表行 / 侧栏这类只放一行字的地方) */
export function cardSubtitle(card: MediaCard, t: Translate): string | undefined {
  const parts = cardSubtitleParts(card, t, true);
  return parts.length ? parts.map((x) => x.text).join(" · ") : undefined;
}

/** 封面右下角的数字: 评分 > 集数 > 时长 (h:mm:ss) */
export function cardStat(card: MediaCard, t: Translate): string | undefined {
  if (card.rating) return `★ ${card.rating.toFixed(1)}`;
  const isMusic = card.mediaType === "album" || card.mediaType === "song";
  if (!isMusic && card.totalEpisodes && card.totalEpisodes > 1) return t("episodes.total", { n: card.totalEpisodes });
  const s = card.durationSeconds;
  if (!s || s <= 0 || isMusic) return undefined;
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = s % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h ? `${h}:${pad(m)}:${pad(x)}` : `${m}:${pad(x)}`;
}
