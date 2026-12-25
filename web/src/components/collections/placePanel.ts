/**
 * 「加入片单」面板放哪: 按钮下面放得下就在下面; 不然放按钮右边 (底边对齐, 不挡标题); 右边也不够才放上面。
 * 最后收进可用的范围里: 左右不出屏幕, 下面不压到播放条。
 */
export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

const GAP = 10;
const EDGE = 12;

/** @param area 可用的范围: 整个窗口去掉底部播放条占的那一截 */
export function placePanel(anchor: Box, panel: { width: number; height: number }, area: { width: number; bottom: number }): { left: number; top: number } {
  const fitsBelow = anchor.bottom + GAP + panel.height <= area.bottom - EDGE;
  const fitsRight = anchor.right + GAP + panel.width <= area.width - EDGE;
  const [left, top] = fitsBelow ? [anchor.left, anchor.bottom + GAP] : fitsRight ? [anchor.right + GAP, anchor.bottom - panel.height] : [anchor.left, anchor.top - GAP - panel.height];
  return {
    left: Math.max(EDGE, Math.min(left, area.width - EDGE - panel.width)),
    top: Math.max(EDGE, Math.min(top, area.bottom - EDGE - panel.height)),
  };
}
