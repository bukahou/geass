/**
 * v2 改版的基础组件 (「放映厅」设计, 对齐 iOS)。
 *
 * ⭐ 页面只从这里 import; 组件内部怎么拆是这个目录自己的事。
 * ⭐ 本站唯一的一套基础组件 (旧组件已于 2026-09-30 随改版整体删除, 不并存)。
 */
export { DeskCover } from "./DeskCover";
export { MediaCardTile } from "./MediaCardTile";
export { DeskCard } from "./DeskCard";
export { Shelf } from "./Shelf";
export { ScopeChip } from "./ScopeChip";
export { SectionSkeleton, SectionEmpty, SectionFailure } from "./SectionState";
export { useMediaTypeLabel } from "./useMediaTypeLabel";
export { useSection, type SectionState } from "./useSection";
export { useInfiniteCards, type LoadPage } from "./useInfiniteCards";
export { ASPECT, coverAspect, gridColumns, shelfCardWidth } from "./mediaType";
export { prefersReducedMotion, smoothOrInstant, useReducedMotion } from "./reducedMotion";
