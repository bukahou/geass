# syntax=docker/dockerfile:1
# web-admin (管理后台 SSR) —— 与 web/Dockerfile 同模式 (node + .next/standalone)。
# 构建阶段钉在 $BUILDPLATFORM 只跑一次, 运行阶段按 TARGETPLATFORM 出多架构镜像;
# 理由与原生二进制排查结论见 web/Dockerfile 头部注释 (web-admin 同样 images.unoptimized: true)。

# ---------- 构建阶段 (原生架构, 只跑一次) ----------
FROM --platform=$BUILDPLATFORM node:22-alpine AS builder
WORKDIR /app

RUN apk add --no-cache libc6-compat

COPY package*.json ./
# npm ci: 严格按 package-lock.json 安装, 锁文件与 package.json 不一致时直接失败
#   (--frozen-lockfile 是 yarn 的参数, npm install 会忽略它)
RUN npm ci

COPY . .
# NEXT_PUBLIC_* 是 build-time 烙进 bundle 的, 运行时改 env 无效。
# ⛔ 不给默认值: 没传时 next.config.ts 让 next build 直接失败。
ARG NEXT_PUBLIC_API_BASE
ENV NEXT_PUBLIC_API_BASE=${NEXT_PUBLIC_API_BASE}
RUN npm run build

# ---------- 运行阶段 (按 TARGETPLATFORM 各一份) ----------
FROM node:22-alpine
WORKDIR /app

RUN apk add --no-cache libc6-compat

# 以官方镜像自带的 node 用户运行 (不用 root); 文件归它所有
COPY --from=builder --chown=node:node /app/.next/standalone ./
COPY --from=builder --chown=node:node /app/.next/static ./.next/static

ENV NODE_ENV=production
ENV PORT=3000
EXPOSE 3000

USER node
CMD ["node", "server.js"]
