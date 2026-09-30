import type { NextConfig } from "next";

/**
 * 唯一的构建目标: standalone (SSR) → Docker 镜像 → K8s (见 CLAUDE.md「设计原则 #12」)。
 *
 * ⚠️ 2026-09-30 起【不再有静态导出】: CF Pages 的静态副本已下线 (用户裁定)。
 *   原先的 BUILD_TARGET=static 分支连同 build:static 脚本一并删除 ——
 *   作品页等动态路由本来就不支持静态导出, 留着只会让那边每次构建失败。
 */
const nextConfig: NextConfig = {
  output: "standalone",
  images: {
    unoptimized: true,
    remotePatterns: [
      {
        protocol: "https",
        hostname: "**.bukahou.com",
      },
      {
        protocol: "http",
        hostname: "localhost",
      },
    ],
  },
};

export default nextConfig;
