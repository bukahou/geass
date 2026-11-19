import type { NextConfig } from "next";

// NEXT_PUBLIC_API_BASE 在构建期烙进 bundle, 没有安全的默认值 (任何默认值都是某个真实环境的地址)。
// 缺了就让 next build / next dev 直接失败。本地开发由 .env.development 提供; 镜像由 release.yml 传入。
if (!process.env.NEXT_PUBLIC_API_BASE) {
  throw new Error("NEXT_PUBLIC_API_BASE 未设置: 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_API_BASE");
}

/**
 * 管理后台是【单构建目标 SSR】(standalone → Docker → K8s, 与 geass-v3-web 同模式)。
 *
 * 2026-08-30 从静态导出改为 SSR (用户拍板): 部署进集群 geass-v3 ns, 走
 * cc.bukahou.com → CF Tunnel → public-ingress → geass-v3-web-admin:3000。
 * 只有一个构建目标 (standalone)
 * (那是内容站的容灾需求, 管理台没有)。
 */
const nextConfig: NextConfig = {
  output: "standalone",
  images: { unoptimized: true },
};

export default nextConfig;
