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
# 原生二进制: standalone 里唯一的 .node 是 sharp, 而构建阶段跑在 amd64 上, 只装了 x64 版。
# 图片缩放 (next.config 的 images) 打开后运行时会真的加载 sharp ⇒ arm64 镜像必须带 arm64 版,
# 否则缩放全部失败。下面单独一个 sharp 阶段: 仍在原生架构跑 (不进 QEMU), 用 npm 的
# --os / --cpu / --libc 按 TARGETARCH 取对应平台的预编译包, 版本与 package-lock.json 一致。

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
# 构建的源码 commit（短 sha），CI 传入；layout.tsx 渲染成 <meta name="build">，线上「跑的是哪个 commit」看页面源码即可核对
# （2026-10-25 为验证 VM 的 CD 链而加；本地 build 不传时为 "dev"）
ARG NEXT_PUBLIC_BUILD_SHA=dev
ENV NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL}
ENV NEXT_PUBLIC_BUILD_SHA=${NEXT_PUBLIC_BUILD_SHA}

ENV NEXT_SKIP_ESLINT=1
RUN npm run build

# ---------- sharp 预编译包 (原生架构跑, 按目标架构取) ----------
# ⭐ 只下载预编译二进制, 不运行任何安装脚本 (--ignore-scripts); 版本取自锁文件, 不另起一个版本号。
FROM --platform=$BUILDPLATFORM node:22-alpine AS sharp
ARG TARGETARCH
WORKDIR /sharp
COPY package-lock.json ./lock.json
RUN SHARP_VERSION=$(node -p "require('./lock.json').packages['node_modules/sharp'].version") \
 && CPU=$([ "$TARGETARCH" = "arm64" ] && echo arm64 || echo x64) \
 && npm install --no-save --no-package-lock --ignore-scripts --os=linux --libc=musl --cpu=$CPU "sharp@${SHARP_VERSION}" \
 && ls node_modules/@img

# ---------- 运行阶段 (按 TARGETPLATFORM 各一份) ----------
FROM node:22-alpine
WORKDIR /app

RUN apk add --no-cache libc6-compat

# 以官方镜像自带的 node 用户运行 (不用 root); 文件归它所有。
# ⚠️ 运行时会往 .next/cache/images 写缩放后的图片缓存 —— .next 归 node 所有, 所以写得进去。
COPY --from=builder --chown=node:node /app/.next/standalone ./
COPY --from=builder --chown=node:node /app/.next/static ./.next/static
COPY --from=builder --chown=node:node /app/public ./public
# 目标架构的 sharp 二进制 (amd64 时与 standalone 里已有的那份相同)
COPY --from=sharp --chown=node:node /sharp/node_modules/@img ./node_modules/@img

ENV NODE_ENV=production
ENV PORT=3000
# 图片缩放要从容器里去 CDN 取原图。Node 的双栈择优连接缺省只给每个地址 250 ms, 握手慢一点 (丢一个 SYN 就要 1 秒)
# 就放弃 IPv4 改试 IPv6; 集群没有 IPv6 出口 ⇒ 两个都失败, 这张图 500。放宽到 2.5 秒, 并先试 IPv4。
ENV NODE_OPTIONS="--network-family-autoselection-attempt-timeout=2500 --dns-result-order=ipv4first"
EXPOSE 3000

USER node
CMD ["node", "server.js"]
