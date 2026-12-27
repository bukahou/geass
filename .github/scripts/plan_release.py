#!/usr/bin/env python3
"""决定这次发布要构建哪些服务: 每个服务各自以【当前环境已部署的 commit】为基准比较改动。

为什么不再用「这次推送改了什么」:
  release.yml 每个分支只允许一个在跑、一个排队; 第三个推送进来时, 排队的那次会被取消。
  若只看本次推送, 被取消那次改到的服务就静默漏建 —— 线上跑的永远是旧镜像, 没有任何报错。
  以 config 仓 source-<服务>.json 记的已部署 sha 为基准后, 被取消的、构建失败的,
  下一次运行都会自动补上。

输入 (环境变量):
  ENV_DIR      dev / prod, 决定读 config 仓哪个目录
  HEAD_SHA     本次要发布的 commit
  FORCE        workflow_dispatch 填的服务列表 (逗号分隔); 非空时只建这些
  GH_TOKEN     读 config 仓的令牌
  SOURCE_DIR   (本地调试) 从这个目录读 source-<服务>.json, 不走 GitHub API
输出: GITHUB_OUTPUT 里的 services (Go 服务 JSON 数组) / web, 以及 GITHUB_STEP_SUMMARY 的明细表。
"""

from __future__ import annotations

import fnmatch
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

CONFIG_REPO = "bukahou/config"
SOURCE_PATH = "clusters/requiem/apps/geass/{env}/source-{svc}.json"

# 与 on.push.paths-ignore 一致: 只改这些不算改动 (混在代码提交里时也不触发)。
IGNORED = ["*.md", "docs/*", "LICENSE"]

# 所有 Go 服务共同依赖的路径。改 release.yml 也会让全部 Go 服务重建 (构建方式变了)。
SHARED = ["pkg/*", "go.mod", "go.sum", "deploy/docker/*", ".github/workflows/release.yml"]

# 卡片字段规则: 网关的浏览卡片与 history / favorite 补全的「我的」卡片都经这几个包 (改了要一起重建, 否则两处卡片不一致)。
CARD_RULES = ["internal/cardmeta/*", "internal/mediatitle/*", "internal/namelist/*"]

# 作品类型的登记 (有哪几类、哪些私密): 各服务的白名单与网关的门禁都引用它, 加一类时要一起重建。
MEDIA_TYPES = "internal/mediatype/*"

# 第三方登录结束后把浏览器送回哪里: 网关与 user 都会送, 形状必须一样, 改了要一起重建。
LOGIN_RETURN = "internal/loginreturn/*"

# 服务 → (是否吃 SHARED, 自己的路径)。fnmatch 的 * 跨目录匹配, 所以 "cmd/auth/*" 覆盖整棵子树。
# ⭐ 以 `go list -deps ./cmd/<服务>` 为准: test_plan_release.py 逐个服务核对 (依赖到的包都在规则里、
#    自己的规则都对应实际依赖), 新增 import 后规则没跟上, 测试会红。
FILTERS: dict[str, tuple[bool, list[str]]] = {
    "auth": (True, ["cmd/auth/*", "internal/auth/*", "gen/auth/*"]),
    # user 登录时调 auth 签 token, 编译期依赖 gen/auth
    "user": (True, ["cmd/user/*", "internal/user/*", "gen/user/*", "gen/auth/*", LOGIN_RETURN]),
    "media": (True, ["cmd/media/*", "internal/media/*", "gen/media/*", "internal/namelist/*", "internal/mediaurl/*"]),
    # mediaclient 是 history / favorite 共用的拼作品信息门面 (经它依赖 gen/media), 改它两个服务都要重建;
    # 漏了的后果是只有一个服务拿到新版本, 两者行为不一致时很难想到是这里。
    # cardmeta / mediatitle / namelist 是 mediaclient 与网关卡片共用的卡片字段规则 (go list -deps 可查), 同理。
    "history": (True, ["cmd/history/*", "internal/history/*", "gen/history/*", "gen/media/*", "internal/mediaclient/*", MEDIA_TYPES, *CARD_RULES]),
    "favorite": (True, ["cmd/favorite/*", "internal/favorite/*", "gen/favorite/*", "gen/media/*", "internal/mediaclient/*", MEDIA_TYPES, *CARD_RULES]),
    # library 自己的 client 直接调 media / history / favorite (不经 mediaclient)
    "library": (True, ["cmd/library/*", "internal/library/*", "gen/library/*", "gen/media/*", "gen/history/*", "gen/favorite/*", MEDIA_TYPES]),
    # mediaurl 是 media 与 admin 共用的封面地址规则, 改它两个服务都要重建
    "admin": (True, ["cmd/admin/*", "internal/admin/*", "gen/admin/*", "internal/mediaurl/*", MEDIA_TYPES]),
    # gateway 是 BFF, 编译期依赖全部下游的 gen 包与自己的 gen/openapi;
    # gen/openapi 只有它消费, 所以不放进 SHARED (否则改 OpenAPI 会重建全部 Go 服务)。
    # 契约原文 (api/openapi) 编进网关, 运行时按它校验请求: 只改了约束、生成代码没变时也要重建。
    "gateway": (True, [
        "cmd/gateway/*", "internal/gateway/*", "api/openapi/*", "gen/openapi/*", "gen/admin/*", "gen/auth/*",
        "gen/user/*", "gen/media/*", "gen/history/*", "gen/favorite/*", "gen/library/*", MEDIA_TYPES, LOGIN_RETURN, *CARD_RULES,
    ]),
    # 前端 SSR 镜像走自己的 job, 不吃 Go 侧的 SHARED。
    "web": (False, ["web/*"]),
}
FRONTENDS = ("web",)


def git(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", *args], capture_output=True, text=True)


def deployed_sha(svc: str, env_dir: str) -> str | None:
    """读当前环境已部署的 commit; 文件不存在返回 None (新服务), 其余读取失败直接抛出。"""
    rel = SOURCE_PATH.format(env=env_dir, svc=svc)
    local = os.environ.get("SOURCE_DIR")
    if local:
        path = os.path.join(local, f"source-{svc}.json")
        if not os.path.exists(path):
            return None
        with open(path, encoding="utf-8") as f:
            return json.load(f).get("sha") or None
    req = urllib.request.Request(
        f"https://api.github.com/repos/{CONFIG_REPO}/contents/{rel}",
        headers={
            "Authorization": f"Bearer {os.environ['GH_TOKEN']}",
            "Accept": "application/vnd.github.raw",
            "X-GitHub-Api-Version": "2022-11-28",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            return json.loads(resp.read().decode("utf-8")).get("sha") or None
    except urllib.error.HTTPError as e:
        if e.code == 404:
            return None
        raise


def changed_files(base: str, head: str) -> list[str]:
    out = git("diff", "--name-only", base, head)
    if out.returncode != 0:
        raise RuntimeError(f"git diff {base}..{head} 失败: {out.stderr.strip()}")
    return [p for p in out.stdout.splitlines() if p and not any(fnmatch.fnmatchcase(p, g) for g in IGNORED)]


def matches(svc: str, path: str) -> bool:
    use_shared, own = FILTERS[svc]
    patterns = (SHARED if use_shared else []) + own
    return any(fnmatch.fnmatchcase(path, g) for g in patterns)


def plan(env_dir: str, head: str) -> list[tuple[str, bool, str]]:
    """返回 [(服务, 是否构建, 原因)]。"""
    rows = []
    for svc in FILTERS:
        base = deployed_sha(svc, env_dir)
        if base is None:
            rows.append((svc, True, "没有已部署记录"))
            continue
        if git("cat-file", "-e", f"{base}^{{commit}}").returncode != 0:
            rows.append((svc, True, f"已部署的 {base[:7]} 不在本仓历史里"))
            continue
        if git("merge-base", "--is-ancestor", base, head).returncode != 0:
            rows.append((svc, True, f"已部署的 {base[:7]} 不是 {head[:7]} 的祖先"))
            continue
        hits = [p for p in changed_files(base, head) if matches(svc, p)]
        if hits:
            more = f" 等 {len(hits)} 个文件" if len(hits) > 1 else ""
            rows.append((svc, True, f"{base[:7]}..{head[:7]} 改了 {hits[0]}{more}"))
        else:
            rows.append((svc, False, f"{base[:7]}..{head[:7]} 无相关改动"))
    return rows


def forced(force: str) -> list[tuple[str, bool, str]]:
    want = [s.strip() for s in force.split(",") if s.strip()]
    unknown = [s for s in want if s not in FILTERS]
    if unknown:
        raise SystemExit(f"未知服务: {', '.join(unknown)} (可选: {', '.join(FILTERS)})")
    return [(svc, svc in want, "手动指定" if svc in want else "未指定") for svc in FILTERS]


def main() -> int:
    env_dir = os.environ["ENV_DIR"]
    head = os.environ["HEAD_SHA"]
    force = os.environ.get("FORCE", "").strip()
    rows = forced(force) if force else plan(env_dir, head)

    services = [svc for svc, build, _ in rows if build and svc not in FRONTENDS]
    flags = {svc: any(s == svc and b for s, b, _ in rows) for svc in FRONTENDS}

    lines = [f"services={json.dumps(services)}"] + [f"{k}={'true' if v else 'false'}" for k, v in flags.items()]
    out_path = os.environ.get("GITHUB_OUTPUT")
    if out_path:
        with open(out_path, "a", encoding="utf-8") as f:
            f.write("\n".join(lines) + "\n")
    summary = ["### 构建计划 (" + env_dir + ")", "", "| 服务 | 构建 | 依据 |", "|---|---|---|"]
    summary += [f"| {svc} | {'✅' if build else '—'} | {why} |" for svc, build, why in rows]
    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary_path:
        with open(summary_path, "a", encoding="utf-8") as f:
            f.write("\n".join(summary) + "\n")
    print("\n".join(summary))
    print("\n".join(lines))
    return 0


if __name__ == "__main__":
    sys.exit(main())
