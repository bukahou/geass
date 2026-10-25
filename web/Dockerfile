# syntax=docker/dockerfile:1
# ============================================================
# web (前端 SSR) —— 多架构镜像, 构建阶段只在原生架构跑一次 (方案 A)
# ============================================================
# next build 的产物 (.next/standalone + .next/static) 是纯 JS, 与 CPU 架构无关。
# 此前 buildx 对 linux/amd64,linux/arm64 各跑一遍完整构建阶段, arm64 那份在
# QEMU 里模拟执行 —— 2026-09-05 web-admin 的 arm64 模拟构建在 npm install 阶段
# 挂了 53 分钟, 正常时也要 ~10 分钟。
#
# `--platform=$BUILDPLATFORM` 把构建阶段钉在 runner 的原生架构 (CI 上是 amd64),
# 只有运行阶段按 TARGETPLATFORM 各出一份镜像 (仅 COPY 产物 + apk 装一个包)。
#
# 原生二进制排查 (2026-09-06): standalone 里唯一的 .node 是 sharp (x64 版), 但
# next.config 是 images.unoptimized: true, 图片优化器不会加载它 —— arm64 镜像里
# 它是死重量而非错误。arm64 真跑 (树莓派节点 / → 200) 已实测验证, 见 PR 记录。
# ⚠️ 若将来把 unoptimized 关掉, 这个前提就破了, 需要为 TARGETPLATFORM 单独装 sharp。

# ---------- 构建阶段 (原生架构, 只跑一次) ----------
FROM --platform=$BUILDPLATFORM node:22-alpine AS builder
WORKDIR /app

RUN apk add --no-cache libc6-compat

COPY package*.json ./
RUN npm install --frozen-lockfile

COPY . .

# ⚠️⚠️ NEXT_PUBLIC_* 必须在这里【显式声明 ARG】才收得到 --build-arg。
#
# 2026-09-06 发现: release.yml 一直在传 NEXT_PUBLIC_API_URL / NEXT_PUBLIC_MEDIA_URL,
# 而本文件从未声明它们 —— Docker 静默忽略未声明的 build-arg (只给一句 warning),
# 于是构建时这两个变量根本不存在, next build 落到代码里的默认值:
#   web/src/api/core/config.ts: process.env.NEXT_PUBLIC_API_URL || "https://geass-api.bukahou.com"
# 默认值恰好就是 prod 的地址, 所以 prod 一直"看起来正常", 缺陷被默认值掩盖了整整一段时间。
# ⭐ 直到 dev 环境上线才暴露: dev 的前端 bundle 里烙的仍是 prod 的 API。
#    (对照组 web-admin/Dockerfile 一直有 ARG 声明, 它的 dev 镜像烙的就是 dev 域名 —— 实测确认。)
#
# ⛔ 默认值刻意设成 prod 的地址是【危险的】: 传参失败时症状与成功完全一样。
#    这里不给默认值, 传参失败就会在 build 时落到代码的 fallback ——
#    至少 docker 会打出 "unused build argument" 之外的空值行为差异, 且 CI 一定传。
ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_MEDIA_URL
# 构建的源码 commit（短 sha），CI 传入；layout.tsx 渲染成 <meta name="build">，线上「跑的是哪个 commit」看页面源码即可核对
# （2026-10-25 为验证 VM 的 CD 链而加；本地 build 不传时为 "dev"）
ARG NEXT_PUBLIC_BUILD_SHA=dev
ENV NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL}
ENV NEXT_PUBLIC_MEDIA_URL=${NEXT_PUBLIC_MEDIA_URL}
ENV NEXT_PUBLIC_BUILD_SHA=${NEXT_PUBLIC_BUILD_SHA}

ENV NEXT_SKIP_ESLINT=1
RUN npm run build

# ---------- 运行阶段 (按 TARGETPLATFORM 各一份) ----------
FROM node:22-alpine
WORKDIR /app

RUN apk add --no-cache libc6-compat

COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static
COPY --from=builder /app/public ./public

ENV NODE_ENV=production
ENV PORT=3000
EXPOSE 3000

CMD ["node", "server.js"]
