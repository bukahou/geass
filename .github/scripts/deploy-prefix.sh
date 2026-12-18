#!/usr/bin/env bash
# 输出回写 config 仓时镜像名的前缀: 该环境的 Pod 从哪个镜像仓库拉。
# 读 ENV_DIR (dev / prod) 与对应的仓库变量 DEPLOY_REGISTRY_DEV / DEPLOY_REGISTRY_PROD:
#   ghcr.io          → "ghcr.io/"
#   docker.io 或不设 → ""  (产出与只推 Docker Hub 时相同: bukahou/geass-v3-x)
#   其他取值         → 失败退出, 不让写错的变量静默落回某个仓库
# 按环境选变量放在 shell 里, 不用表达式 `a && b || c`: 后者在 dev 的值为空时会落到 prod 的值上。
set -euo pipefail
if [ "${ENV_DIR}" = "dev" ]; then
  registry="${DEPLOY_REGISTRY_DEV:-}"
else
  registry="${DEPLOY_REGISTRY_PROD:-}"
fi
case "${registry}" in
  "" | docker.io) prefix="" ;;
  ghcr.io) prefix="ghcr.io/" ;;
  *)
    echo "::error::${ENV_DIR} 的 DEPLOY_REGISTRY 取值「${registry}」无法识别 (只认 ghcr.io、docker.io 或不设)" >&2
    exit 1
    ;;
esac
echo "Pod 拉取仓库 (${ENV_DIR}): ${registry:-docker.io}" >&2
printf '%s' "${prefix}"
