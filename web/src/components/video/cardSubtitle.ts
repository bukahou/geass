/**
 * 卡片副文案: 「许嵩 · 2019 · 全 12 集」。真理源: iOS `RecentlyAddedRow.subtitle`。
 *
 * ⭐ 这是【展示格式】(把几个已有字段拼成一行), 不是业务判断, 所以在前端。
 * ⛔ 不写"昨天加入"这种相对时间: 卡片上【没有】入库时间字段, 编一个就是假的。
 */
import type { MediaCard } from "@/api/v2/generated/model";

type Translate = (key: string, values?: Record<string, string | number>) => string;

export function cardSubtitle(card: MediaCard, t: Translate): string | undefined {
  const parts: string[] = [];
  if (card.artist) parts.push(card.artist);
  if (card.year) parts.push(String(card.year));
  // ⚠️ 专辑 / 歌曲的 totalEpisodes 是曲目数, 不是「集」—— 音乐卡片按设计稿只写歌手 · 年份
  const isMusic = card.mediaType === "album" || card.mediaType === "song";
  if (!isMusic && card.totalEpisodes && card.totalEpisodes > 0) {
    parts.push(
      t(card.isCompleted ? "episodes.completed" : "episodes.total", { n: card.totalEpisodes }),
    );
  }
  return parts.length ? parts.join(" · ") : undefined;
}
