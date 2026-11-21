import type { NextConfig } from "next";

// NEXT_PUBLIC_API_URL 在构建期烙进 bundle, 没有安全的默认值 (任何默认值都是某个真实环境的地址,
// 传参失败时与成功症状相同)。缺了就让 next build / next dev 直接失败。
// 本地开发由 .env.development 提供; 镜像由 release.yml 以 --build-arg 传入。
if (!process.env.NEXT_PUBLIC_API_URL) {
  throw new Error("NEXT_PUBLIC_API_URL 未设置: 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_API_URL");
}

/**
 * 唯一的构建目标: standalone (SSR) → Docker 镜像 → K8s。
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
