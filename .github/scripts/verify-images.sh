#!/usr/bin/env bash
# 核对推上去的多架构镜像。用法: verify-images.sh <期望的索引摘要> <镜像引用>...
#
# 每个引用都要指向同一个索引摘要 (两个仓库推的是同一份), 且平台正好是 amd64 + arm64。
# 平台只在 docker.io 以外的那份上看: 摘要相同就是同一份内容, 不用看两遍。
# docker.io 只发 HEAD 取摘要: 取一次 manifest 算一次拉取, 额度用完会被 429 拒绝; HEAD 不计入。
set -euo pipefail
want="$1"
shift

# 令牌与登录凭证经 curl 的标准输入配置传 (-K -), 不出现在命令行参数和输出里。
curl_with_header() { # <请求头> <curl 参数>...
  local header="$1"
  shift
  { [ -z "${header}" ] || printf 'header = "%s"\n' "${header}"; } |
    curl -fsS --max-time 30 --retry 3 --retry-delay 5 -K - "$@"
}

docker_hub_digest() { # <仓库, 如 bukahou/geass-v3-web> <标签>
  local repo="$1" tag="$2" login token
  # 登录过就用登录的身份 (docker login 写在 config.json 里), 否则匿名
  login=$(jq -r '.auths["https://index.docker.io/v1/"].auth // empty' "${DOCKER_CONFIG:-${HOME}/.docker}/config.json" 2>/dev/null || true)
  token=$(curl_with_header "${login:+Authorization: Basic ${login}}" \
    "https://auth.docker.io/token?service=registry.docker.io&scope=repository:${repo}:pull" | jq -er .token)
  curl_with_header "Authorization: Bearer ${token}" --head \
    -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json" \
    "https://registry-1.docker.io/v2/${repo}/manifests/${tag}" |
    tr -d '\r' | awk 'tolower($1) == "docker-content-digest:" { print $2 }'
}

archs_checked=false
for ref in "$@"; do
  case "${ref}" in
    docker.io/*)
      path="${ref#docker.io/}"
      got=$(docker_hub_digest "${path%:*}" "${path##*:}")
      echo "${ref} → ${got:-没有返回摘要}"
      ;;
    *)
      got=$(docker buildx imagetools inspect "${ref}" --format '{{.Manifest.Digest}}')
      # 索引里的构建证明条目平台是 unknown/unknown, 不算平台
      archs=$(docker buildx imagetools inspect --raw "${ref}" |
        jq -r '[.manifests[].platform | select(.os != "unknown") | .architecture] | sort | join(",")')
      echo "${ref} → ${got} (${archs})"
      [ "${archs}" = "amd64,arm64" ] || { echo "::error::${ref} 的架构是「${archs}」, 应为 amd64,arm64"; exit 1; }
      archs_checked=true
      ;;
  esac
  [ "${got}" = "${want}" ] || { echo "::error::${ref} 的摘要是 ${got:-空}, 应为 ${want}"; exit 1; }
done
[ "${archs_checked}" = true ] || { echo "::error::没有核对过架构: 至少要给一个 docker.io 以外的引用"; exit 1; }
