/**
 * v2 改版的基础组件 (「放映厅」设计, 对齐 iOS)。
 *
 * ⭐ 页面只从这里 import; 组件内部怎么拆是这个目录自己的事。
 * ⚠️ 迁移期与旧的 components/media 等并存, 七个阶段迁完后旧组件整体删除。
 */
export { DeskCover } from "./DeskCover";
export { MediaCardTile } from "./MediaCardTile";
export { DeskCard } from "./DeskCard";
export { Shelf } from "./Shelf";
export { ScopeChip } from "./ScopeChip";
export { SectionSkeleton, SectionEmpty, SectionFailure } from "./SectionState";
export { useMediaTypeLabel } from "./useMediaTypeLabel";
export { ASPECT, coverAspect, shelfCardWidth } from "./mediaType";
