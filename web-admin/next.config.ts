import type { NextConfig } from "next";

/**
 * 管理后台是【单构建目标】—— 只有静态导出, 没有 SSR。
 *
 * 与 web/ 的双目标 (CLAUDE.md 设计原则 #12) 刻意不同:
 * web 是内容站, SSR 有真实价值 (OG tag / 动态路由); 管理后台是纯操作面板,
 * 全部数据都在登录后由浏览器拉取, SSR 不会渲染出任何有意义的内容。
 * 单目标 = 不背 BUILD_TARGET 分叉, CF Pages 直接 `npm run build` 出 out/。
 */
const nextConfig: NextConfig = {
  output: "export",
  trailingSlash: true, // 目录式路径 (/users/ → users/index.html), CF Pages 直接可服务
  images: { unoptimized: true },
};

export default nextConfig;
