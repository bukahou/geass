/**
 * 黑之骑士团徽章 —— 站内图标。
 *
 * path 数据【逐字取自】品牌主源 config/branding/mark.svg，
 * 不要手改：改形状去改主源，然后重跑
 *   python3 ~/work/github/config/branding/generate.py --color '#8b7cf6' \
 *     --out <本仓>/web-admin/src/app --sizes 512,180
 * 重新生成标签页图标（app/icon.svg / icon.png / apple-icon.png）。
 *
 * 这里内联而非 <img src="/icon.svg">，是因为主源刻意用 currentColor：
 * 内联后自动继承 var(--accent)，改主题 token 不必重新生成图标；顺带省一个请求。
 */
export function GeassMark({ size = 18 }: { size?: number }) {
  return (
    <svg viewBox="0 0 100 100" width={size} height={size} aria-hidden="true"
      style={{ display: "block", flexShrink: 0 }}>
      <path fill="currentColor" fillRule="evenodd" d="M49.89,11.85 54.21,30.75 54.21,31.44 51.37,34.97 52.73,63.55 61.50,57.06 56.72,48.86 56.72,48.52 99.66,28.02 64.01,49.89 74.49,79.84 64.92,62.98 64.24,62.19 52.62,73.80 50.11,87.47 49.89,88.04 47.27,73.69 35.65,62.19 34.97,62.98 25.40,79.84 35.88,49.89 0.23,28.02 43.17,48.52 43.17,48.86 38.38,57.06 47.15,63.55 48.52,34.97 45.67,31.44 45.67,30.75 49.89,11.96Z" />
    </svg>
  );
}
