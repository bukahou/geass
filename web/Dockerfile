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
# npm ci: 严格按 package-lock.json 安装, 锁文件与 package.json 不一致时直接失败
#   (--frozen-lockfile 是 yarn 的参数, npm install 会忽略它)
RUN npm ci

COPY . .

# ⚠️⚠️ NEXT_PUBLIC_* 必须在这里【显式声明 ARG】才收得到 --build-arg:
# Docker 对未声明的 build-arg 只给一句 warning 就忽略。
# ⛔ 不给默认值 —— 任何默认值都是某个真实环境的地址, 传参失败时与成功症状相同;
#    没传时 next.config.ts 让 next build 直接失败。
ARG NEXT_PUBLIC_API_URL
# 给哪个环境构建的 (prod / dev), 同样没有默认值、没传就构建失败
ARG NEXT_PUBLIC_DEPLOY_ENV
# 构建的源码 commit（短 sha），CI 传入；layout.tsx 渲染成 <meta name="build">，线上「跑的是哪个 commit」看页面源码即可核对
# （2026-10-25 为验证 VM 的 CD 链而加；本地 build 不传时为 "dev"）
ARG NEXT_PUBLIC_BUILD_SHA=dev
ENV NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL}
ENV NEXT_PUBLIC_DEPLOY_ENV=${NEXT_PUBLIC_DEPLOY_ENV}
ENV NEXT_PUBLIC_BUILD_SHA=${NEXT_PUBLIC_BUILD_SHA}

ENV NEXT_SKIP_ESLINT=1
RUN npm run build

# ---------- 运行阶段 (按 TARGETPLATFORM 各一份) ----------
FROM node:22-alpine
WORKDIR /app

RUN apk add --no-cache libc6-compat

# 以官方镜像自带的 node 用户运行 (不用 root); 文件归它所有。运行时不往 .next 写东西 (后台重做的网页只留在内存、图片不做服务端优化)
COPY --from=builder --chown=node:node /app/.next/standalone ./
COPY --from=builder --chown=node:node /app/.next/static ./.next/static
COPY --from=builder --chown=node:node /app/public ./public

ENV NODE_ENV=production
ENV PORT=3000
EXPOSE 3000

USER node
CMD ["node", "server.js"]
