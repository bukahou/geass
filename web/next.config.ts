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
  /**
   * 图片缩放: 封面、剧照、头图经 /_next/image 按显示宽度取一档 (见 components/desk/image.ts)。
   * ⚠️ 缩放在网页容器里用 sharp 做: 镜像要带上目标架构的 sharp 二进制 (见 Dockerfile 的 sharp 阶段)。
   * ⭐ 封面与剧照换文件时会换地址的情况很少, 缓存一周; 真要立刻生效可以重启网页容器 (缓存在容器的 .next/cache 里)。
   */
  images: {
    minimumCacheTTL: 604800,
    // ⭐ 只放行媒体 CDN (https); ⛔ 不放 localhost —— 否则缩放接口会替请求者去取容器内部的地址
    remotePatterns: [
      {
        protocol: "https",
        hostname: "**.bukahou.com",
      },
    ],
  },
  experimental: {
    // 取原图的超时 (缺省 7 秒): 4K 剧照原图有几 MB, CDN 未命中时从源站拉偶尔超过 7 秒, 超时就是一张 500 的图
    imgOptTimeoutInSeconds: 20,
  },
};

export default nextConfig;
