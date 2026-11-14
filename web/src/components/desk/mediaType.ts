/**
 * 媒体类型的【展示判据】—— 封面比例与货架卡宽。
 *
 * 真理源: iOS `Components/MediaCardTile.swift` 的 coverAspectRatio 与
 * `Components/TagShelf.swift` 的 ShelfMetrics。⭐ 两端一套判据。
 *
 * ⚠️ iOS 那边修过三处"按宽度定尺寸"的 bug, 根因都是某一处没用这份判据而是自己抄了一份。
 * ⛔ 全 Web 只此一份, 卡片 / 货架 / 大图 / 详情头都从这里取。
 */
import type { MediaType } from "@/api/v2/generated/model";

/** 宽 / 高 */
export const ASPECT = {
  /** 竖版海报 2:3 —— ⚠️ 不是 3:4, 海报更窄更高 */
  poster: 2 / 3,
  square: 1,
  /** DMM / FANZA 封套 800×538 ≈ 3:2 */
  sleeve: 3 / 2,
  wide: 16 / 9,
} as const;

/**
 * 这一类的封面是什么形状。
 *
 * ⭐ Record<MediaType, …> 是刻意的: 契约里 MediaType 加了新值, 这里会【编译报错】,
 * 而不是静默落到某个默认比例上 —— 默认比例正是"横图被裁掉左右"那类 bug 的来源。
 */
const COVER_ASPECT: Record<MediaType, number> = {
  anime: ASPECT.poster,
  drama: ASPECT.poster,
  movie: ASPECT.poster,
  // ⚠️ 里番 2026-09-12 由竖版改为 3:2: 实测 120 张横图占 84%, 取 3:2 是【服从多数】,
  // ⛔ 不是"所有封面都是这个形状" —— 剩下 16% 由 DeskCover 的模糊背衬兜住。
  av: ASPECT.sleeve,
  uraanime: ASPECT.sleeve,
  threed: ASPECT.wide,
  clip: ASPECT.wide,
  album: ASPECT.square,
  // ⚠️ 歌曲用所属专辑的封面 ⇒ 与专辑同比例
  song: ASPECT.square,
  // ⚠️ 音声【没有封面】—— 这个比例给的是占位徽记的画框; 方形里徽记留白最匀
  voice: ASPECT.square,
};

export function coverAspect(mediaType: MediaType): number {
  return COVER_ASPECT[mediaType];
}

/**
 * 货架上一张卡有多宽 (px)。
 *
 * ⭐ 按朝向各给一档宽度, 让不同比例的卡高落在同一个带里 (约 150–175)。
 * ⛔ 两种"省事"的做法 iOS 都试过, 都不行:
 *   · 各类型一样宽 → 16:9 只有 65 高, 标题比封面还高, 看不清画面
 *   · 各类型一样高 → 16:9 有 309 宽, 一屏只剩三张半, 信息密度掉一半
 *
 * @param posterWidth 竖版那一档的宽度, 其余朝向由它推出来 (iOS: 96 / 108 / 116 / 124 按屏宽)
 */
export function shelfCardWidth(mediaType: MediaType, posterWidth = 116): number {
  const ratio = coverAspect(mediaType);
  if (ratio <= ASPECT.poster) return posterWidth;
  if (ratio <= ASPECT.square) return posterWidth * 1.5;
  if (ratio < ASPECT.wide) return posterWidth * 2.0;
  return posterWidth * 2.32;
}

/**
 * 单类完整网格 (「全部作品」/ 标签 / 主演) 的固定列数; undefined = 按最小列宽自动排 (竖版海报的默认)。
 *
 * ⭐ 为什么横版要固定列数 (用户 2026-11-14 反馈「打开的瞬间几乎看不到内容」):
 *   自动排时各类型列宽相同 (宽屏最小 150px), 3:2 封套只剩 100px 高, 画面看不清。
 *   先给 AV / 里番 (3:2) 宽屏一行 4 张 (约 310×207), 看效果再定其余类型。
 * ⚠️ 窄屏一行 2 张而不是 4 张: 375px 宽一行 4 张每张不到 90px, 比原来还小。
 * ⛔ 列数按【封面比例】定, 不按类型名写死 —— 与 shelfCardWidth 同一个判据。
 */
export function gridColumns(mediaType: MediaType): 4 | undefined {
  return coverAspect(mediaType) === ASPECT.sleeve ? 4 : undefined;
}
