/**
 * 卡片副文案与封面角标 —— 按设计稿 (整站验收, 用户 2026-10-11 裁定照设计稿)。
 *
 *   动漫 / 剧集   全 12 集 · 2026 · ★ 6.0        连载中: 「更新至 8 集」琥珀高亮
 *   电影          2016 · 106 分钟 · ★ 8.5
 *   专辑          许嵩 · 2019
 *   音声          作者 · 32 分钟
 *   其余 (AV …)   2023 · 162 分钟 [· 12 集] · ★ x
 *
 *   封面右下角:   ★ 评分 / N 集 / 时长 (h:mm:ss), 有哪个用哪个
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

export function cardSubtitleParts(card: MediaCard, t: Translate): SubtitlePart[] {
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
  if (card.rating) p.push({ text: `★ ${card.rating.toFixed(1)}` });
  return p.filter((x): x is SubtitlePart => x !== null);
}

/** 纯文本版 (列表行 / 侧栏这类只放一行字的地方) */
export function cardSubtitle(card: MediaCard, t: Translate): string | undefined {
  const parts = cardSubtitleParts(card, t);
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
