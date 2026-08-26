import type { NextConfig } from "next";

/**
 * 双构建目标 —— 见 CLAUDE.md「设计原则 #12: 前端以 SSR 为准」。
 *
 *   npm run build         → standalone (SSR)，Docker 镜像 → K8s。**开发基准**
 *   npm run build:static  → export     (静态)，CF Pages。**附带产物, 容灾用**
 *
 * 静态导出是 SSR 能力的子集: 能 export 成功的一定能 SSR 跑, 反之不成立。
 * 所以基准是 SSR —— 若以子集为基准, 等于让容灾方案决定主力形态, 能力只会单向收缩。
 *
 * trailingSlash 只在静态模式开: 静态导出走目录式路径 (/music/ → music/index.html),
 * SSR 下没有这个需要, 开着反而让 pathname 比较多一层归一化。
 */
const isStatic = process.env.BUILD_TARGET === "static";

const nextConfig: NextConfig = {
  output: isStatic ? "export" : "standalone",
  ...(isStatic ? { trailingSlash: true } : {}),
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
