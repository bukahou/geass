import type { NextConfig } from "next";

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
