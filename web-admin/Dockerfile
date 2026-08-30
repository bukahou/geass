# web-admin (管理后台 SSR) —— 与 web/Dockerfile 同模式 (node + .next/standalone)。
# ---------- 构建阶段 ----------
FROM node:22-alpine AS builder
WORKDIR /app

RUN apk add --no-cache libc6-compat

COPY package*.json ./
RUN npm install --frozen-lockfile

COPY . .
# NEXT_PUBLIC_* 是 build-time 烙进 bundle 的, 运行时改 env 无效
ARG NEXT_PUBLIC_API_BASE=https://geass-api.bukahou.com
ENV NEXT_PUBLIC_API_BASE=${NEXT_PUBLIC_API_BASE}
RUN npm run build

# ---------- 运行阶段 ----------
FROM node:22-alpine
WORKDIR /app

RUN apk add --no-cache libc6-compat

COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static

ENV NODE_ENV=production
ENV PORT=3000
EXPOSE 3000

CMD ["node", "server.js"]
