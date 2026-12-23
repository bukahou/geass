/**
 * 基础组件与取数小工具 —— 页面只从这里 import; 组件内部怎么拆是这个目录自己的事。
 */
export { Badge, type BadgeTone } from "./Badge";
export { Button, buttonClass } from "./Button";
export { DeskCover, hueOf } from "./DeskCover";
export { MediaCardTile } from "./MediaCardTile";
export { LandscapeCard } from "./LandscapeCard";
export { TopTen } from "./TopTen";
export { ImageTile, ImageTileGrid } from "./ImageTile";
export { SIZES, imageAttrs } from "./image";
export { Seg, type SegItem } from "./Seg";
export { Shelf, ShelfRow } from "./Shelf";
export { ScopeChip, ChipRow } from "./ScopeChip";
export { BlockSkeleton, CardSkeleton, SectionSkeleton, SectionEmpty, SectionFailure } from "./SectionState";
export { MissingNote, type Refilled } from "./MissingNote";
export { countWithMissing } from "./missing";
export { useMediaTypeLabel } from "./useMediaTypeLabel";
export { useSection, type SectionState } from "./useSection";
export { mapSeed, type Seed, type Snapshot } from "./seed";
export { useInfiniteCards, useInfinitePages, type CursorPage, type LoadPage } from "./useInfiniteCards";
export { ASPECT, coverAspect } from "./mediaType";
export { prefersReducedMotion, smoothOrInstant, useReducedMotion } from "./reducedMotion";
