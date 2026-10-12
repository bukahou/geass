/**
 * Geass 徽记 (黑之骑士团) —— 站内 logo。
 *
 * ⭐ 形状唯一权威 = config 仓 `branding/mark.svg`; 下面的 path【逐字】取自它, ⛔ 不要手改 / 另画一版。
 * ⭐ 配色照 iOS app 图标 (branding/palette.md「geass-mobile」行): 墨绿底 #1B211E→#0F1412 + 琥珀徽记,
 *   深色下徽记提亮成 #E3B45A —— 同一个产品, 打开网页和打开 app 看到的是同一个标志。
 *   标签页图标 (app/icon1.svg / icon2.png / apple-icon.png; generate.py 产出 icon.svg / icon.png 后改名) 由 branding/generate.py 用同一配方生成:
 *     python3 generate.py --color '#D9A441' --ground '#1B211E,#0F1412' --mark-width 0.8 --out <web>/src/app --sizes 512
 *     (apple-icon 用 --mark-width 0.6, 与 iOS app 图标一致)
 *
 * 内联 SVG 而不是 <img>: 颜色走 CSS (.geass-mark 的 color), 明暗切换不用两套文件; 也省一个请求。
 * ⚠️ 徽记长宽比 1.305 —— viewBox 取它自身的包围盒, 宽度撑满、纵向自然留白, ⛔ 不拉伸成正方形。
 */
const MARK_PATH =
  "M49.89,11.85 54.21,30.75 54.21,31.44 51.37,34.97 52.73,63.55 61.50,57.06 56.72,48.86 56.72,48.52 99.66,28.02 64.01,49.89 74.49,79.84 64.92,62.98 64.24,62.19 52.62,73.80 50.11,87.47 49.89,88.04 47.27,73.69 35.65,62.19 34.97,62.98 25.40,79.84 35.88,49.89 0.23,28.02 43.17,48.52 43.17,48.86 38.38,57.06 47.15,63.55 48.52,34.97 45.67,31.44 45.67,30.75 49.89,11.96Z";

/** 只有徽记本身 (无底板), 颜色继承 currentColor */
export function GeassGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0.23 11.85 99.43 76.19" className={className} aria-hidden focusable="false">
      <path fill="currentColor" fillRule="evenodd" d={MARK_PATH} />
    </svg>
  );
}

/** app 图标形态: 底板 + 徽记。尺寸由 className (brand-mark / big-mark) 决定 */
export function GeassMark({ className = "brand-mark" }: { className?: string }) {
  return (
    <span className={`geass-mark ${className}`} aria-hidden>
      <GeassGlyph />
    </span>
  );
}
