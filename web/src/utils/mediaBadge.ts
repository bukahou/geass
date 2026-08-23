/**
 * 卡片封面右下角角标的构造 (对齐 iOS MediaDisplayable.displayEpisodeText)。
 *
 * 七类资源共用一个视觉槽位, 但填什么由资源特性决定:
 *   有集数概念 (anime/drama/ura/threed/clip) → 集数
 *   单体作品   (av/movie)                    → 片长
 *
 * 抽到这里而非各自内联三元表达式, 是因为列表页 (mediaResources) 与
 * 全局搜索 (searchResultAdapter) 两条链路各自构造 BaseMediaInfo,
 * 同一套规则会被写两遍 —— 一旦文案或阈值改动必然漂移。
 *
 * 统一约定: 数据缺失 (null / undefined / <=0) 一律返回 undefined,
 * 让卡片不渲染角标, 而不是显示 "0话" 这种噪声。
 */

/** 集数单位: 动画类用「话」, 剧集类用「集」 */
export type EpisodeUnit = "话" | "集";

/**
 * 剧集类角标: 已完结显示「全12话」, 连载中显示「12话」。
 *
 * completed 传 undefined 时不加「全」前缀 —— 适用于本身没有完结概念的资源。
 */
export function episodeBadge(
  total: number | null | undefined,
  completed: boolean | null | undefined,
  unit: EpisodeUnit,
): string | undefined {
  if (!total || total <= 0) return undefined;
  return `${completed ? "全" : ""}${total}${unit}`;
}

/**
 * 多集才显示的角标 (threed / clip / ura_anime)。
 *
 * 这几类资源以单集作品为主 (threed/clip 的 totalEpisodes: 0=未知 1=单集 >1=多集;
 * 里番 186 部 episodes 全为 1)。单集显示「1话」没有信息量, 故只在 >1 时出角标。
 */
export function multiEpisodeBadge(total: number, unit: EpisodeUnit): string | undefined {
  return total > 1 ? `${total}${unit}` : undefined;
}

/** 片长角标: 「137分钟」。av 与 movie 的时长字段单位均为分钟。 */
export function runtimeBadge(minutes: number | null | undefined): string | undefined {
  if (!minutes || minutes <= 0) return undefined;
  return `${minutes}分钟`;
}
