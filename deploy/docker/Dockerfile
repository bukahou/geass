# syntax=docker/dockerfile:1.7
# ============================================================
# Geass — 全部 Go 服务共用 Dockerfile (ARG SERVICE 参数化)
# ============================================================
# 用法:
#   docker buildx build \
#     --platform linux/amd64,linux/arm64 \
#     --build-arg SERVICE=auth \
#     -t bukahou/geass-v3-auth:v1.0.0-<sha7> \
#     -f deploy/docker/Dockerfile . --push
# ============================================================

ARG GO_VERSION=1.26

# -----------------------------------------------------------
# Stage 1: build
# 用 BUILDPLATFORM (native arch) 跑 build, 然后 cross-compile 到 TARGETARCH
# 避免在 QEMU 模拟 arm64 上跑 go build (慢 5-10 倍)
# -----------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build

# buildx 注入的目标平台变量
ARG TARGETOS
ARG TARGETARCH

# 业务参数: 服务名 —— 取值就是 cmd/ 下的目录名。
# 2026-09-08 实有 8 个: auth / user / media / history / favorite / diary / gateway / admin
# (cmd/devstack 是本地开发用的启动器, 不出镜像)。
#
# ⭐ 新增服务【不需要动本文件】: 建好 cmd/<svc>/ 并在 release.yml 的 path filter
# 里加一项就行。⛔ 不要为某个服务写第二个 Dockerfile —— 那会让"构建方式"
# 从一处变成 N 处, 而它们只会在某一次基础镜像升级时才被发现已经不一致了。
ARG SERVICE
RUN test -n "$SERVICE" || (echo "ERROR: SERVICE build-arg 必填" && exit 1)

WORKDIR /src

# 先拷依赖文件单独下载 (利用 docker layer cache, 源码改不影响这层)
COPY go.mod go.sum ./
RUN go mod download

# 再拷源码
COPY . .

# 静态编译, 兼容 distroless/static (无 libc)
# -trimpath: 去 build path 信息
# -ldflags="-s -w": 去符号表 + DWARF debug info, 镜像更小
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" \
    -o /out/app \
    ./cmd/${SERVICE}

# -----------------------------------------------------------
# Stage 2: runtime
# distroless/static:nonroot — ~2MB, 无 shell, 默认非 root 用户
# -----------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/app /app

USER nonroot:nonroot
ENTRYPOINT ["/app"]
