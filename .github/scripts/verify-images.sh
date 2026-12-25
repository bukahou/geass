#!/usr/bin/env bash
# 核对推上去的多架构镜像。用法: verify-images.sh <期望的索引摘要> <镜像引用>...
#
# 每个引用都要指向这个索引摘要, 且平台正好是 amd64 + arm64。
set -euo pipefail
want="$1"
shift
[ "$#" -gt 0 ] || { echo "::error::没有给要核对的镜像引用"; exit 1; }

for ref in "$@"; do
  got=$(docker buildx imagetools inspect "${ref}" --format '{{.Manifest.Digest}}')
  # 索引里的构建证明条目平台是 unknown/unknown, 不算平台
  archs=$(docker buildx imagetools inspect --raw "${ref}" |
    jq -r '[.manifests[].platform | select(.os != "unknown") | .architecture] | sort | join(",")')
  echo "${ref} → ${got} (${archs})"
  [ "${got}" = "${want}" ] || { echo "::error::${ref} 的摘要是 ${got:-空}, 应为 ${want:-空}"; exit 1; }
  [ "${archs}" = "amd64,arm64" ] || { echo "::error::${ref} 的架构是「${archs}」, 应为 amd64,arm64"; exit 1; }
done
