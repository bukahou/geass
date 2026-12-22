import type { NextConfig } from "next";

// NEXT_PUBLIC_API_URL 在构建期烙进 bundle, 没有安全的默认值 (任何默认值都是某个真实环境的地址,
// 传参失败时与成功症状相同)。缺了就让 next build / next dev 直接失败。
// 本地开发由 .env.development 提供; 镜像由 release.yml 以 --build-arg 传入。
if (!process.env.NEXT_PUBLIC_API_URL) {
  throw new Error("NEXT_PUBLIC_API_URL 未设置: 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_API_URL");
}

// 这份网页是给哪个环境构建的, 后台左下角的环境标识用它。同样没有默认值: 猜错 = 在生产上显示成 dev。
const DEPLOY_ENVS = ["prod", "dev", "local"];
if (!DEPLOY_ENVS.includes(process.env.NEXT_PUBLIC_DEPLOY_ENV ?? "")) {
  throw new Error(`NEXT_PUBLIC_DEPLOY_ENV 未设置或不认识 (应为 ${DEPLOY_ENVS.join(" / ")}): 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_DEPLOY_ENV`);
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
   * 图片一律直接用媒体 CDN 的原图 (浏览器 → CDN), 不经过网页容器。
   * ⭐ 出图地址只在 components/desk/image.ts 一处生成; 以后做缩放 (CDN 边缘缩放或预生成小图) 只改那里与这里。
   * ⚠️ 不要在这里打开 Next 自带的缩放: 它在网页容器里做, 容器 CPU 小, 一页几十张没缓存的图会排队超时,
   *   且缓存在容器里、每次发版清空, 图片流量还要经隧道从集群出去。
   */
  images: {
    unoptimized: true,
  },
};

export default nextConfig;
