#!/usr/bin/env python3
"""把 v1 契约里的 /api/auth/* 机械复制进 v2 契约。

# ⭐ 为什么 v2 契约里要有 auth

登录端点【没有 v2 版本】—— 它是横切层, 由共享模块 gokit/localauth 支撑,
不带版本号、不随 v1 下线 (见 gateway.yaml 与 CLAUDE.md)。真理源【永远是】
gateway.yaml。

但 iOS 用 swift-openapi-generator, 而它【一份文档生成一套顶层符号】
(Client / Components / Operations 都是 top-level): 两份文档放进同一个 Swift
module 就是符号冲突, 只能把其中一份拆成独立 Swift Package —— 于是两个 Client
实例、AuthMiddleware 挂两次、同名类型互不相干。那是纯为绕开符号冲突付的结构
成本, 与业务无关。

⇒ 让 v2 契约成为【调用方看到的完整门面清单】: 它描述"打 gateway 能用哪些端点",
auth 本来就在其中。⛔ 这不是所有权声明, 也不解冻 v1。

# ⛔ 为什么用脚本而不是手抄

手抄的两份会漂, 而漂移的症状是"iOS 按契约发的字段后端不认", 且没有任何报错。
⇒ CI 用 --check 跑一遍, 不一致就【构建失败】。
⚠️ 要改 auth 契约: 改 gateway.yaml, 然后跑本脚本。
⛔ 不要直接编辑 gateway-v2.yaml 里的生成块 —— 下一次 --check 会把它判成漂移。
"""
import sys
import yaml

import re

V1 = "api/openapi/gateway.yaml"
GATEWAY_CONFIG = "internal/gateway/config/config.go"
V2 = "api/openapi/gateway-v2.yaml"

PATHS_BEGIN = "  # <<< AUTH-PATHS (generated) —— 由 scripts/sync_auth_paths.py 生成, ⛔ 勿手改 >>>"
PATHS_END = "  # <<< /AUTH-PATHS >>>"
SCHEMAS_BEGIN = "    # <<< AUTH-SCHEMAS (generated) —— 同上, ⛔ 勿手改 >>>"
SCHEMAS_END = "    # <<< /AUTH-SCHEMAS >>>"

# ⚠️ v2 自己已有一个同名 Error (刻意与 v1 同形状: "客户端一套错误处理走两版"),
# 复制会撞名 ⇒ 把 v1 的引用重定向到 v2 自己那个。
SHARED_SCHEMAS = {"Error"}
# v1 的 responses/NotFound 与 parameters/PathID 只被 auth 用到一两处,
# ⛔ 不为它们再开两个标记块 —— 直接改写/内联掉, 少两个会漂的地方。
RESPONSE_REWRITE = {"#/components/responses/NotFound": "#/components/responses/Error"}
PARAM_INLINE = {
    "#/components/parameters/PathID": {
        "name": "id", "in": "path", "required": True, "description": "资源 ID",
        "schema": {"type": "integer", "format": "int64"},
    }
}


def public_paths():
    """从网关配置里读【免认证的精确路径】。

    ⭐ 为什么从 Go 配置里读, 而不是在这里手写一份清单:
    v1 契约的问题③就是"哪些端点要 token 只写在配置里, 契约答不了"。
    这里如果再手写一份, 就是【第三份】清单, 而三份必然有一天不一致 ——
    不一致的症状是 iOS 给 login 带上了 token, 或给 sessions 漏了 token。
    ⇒ 直接从 RESTPublicPaths 的 envDefault 推导, 与网关同一个来源。

    ⚠️ 集群 ConfigMap 会【覆盖】这个默认值 (见 config.go 的注释)。
    两边一直是一致的; 若哪天不一致, 以 ConfigMap 为准, 契约会失真 ——
    ⛔ 所以改 ConfigMap 的公开清单时必须同步改 config.go 的默认值。
    """
    src = open(GATEWAY_CONFIG, encoding="utf-8").read()
    m = re.search(r'RESTPublicPaths\s+string\s+`env:"[^"]+"\s+envDefault:"([^"]*)"`', src)
    if not m:
        sys.exit("⛔ 在 config.go 里找不到 RESTPublicPaths 的 envDefault —— 字段改名了?")
    return {p.strip() for p in m.group(1).split(",") if p.strip()}


def rewrite(node):
    """就地改写 $ref: 响应重定向到 v2 的 Error, 参数内联。"""
    if isinstance(node, dict):
        ref = node.get("$ref")
        if isinstance(ref, str):
            if ref in PARAM_INLINE:
                node.clear()
                node.update(PARAM_INLINE[ref])
                return
            if ref in RESPONSE_REWRITE:
                node["$ref"] = RESPONSE_REWRITE[ref]
                return
        for v in node.values():
            rewrite(v)
    elif isinstance(node, list):
        for v in node:
            rewrite(v)


def collect_schema_refs(node, out):
    if isinstance(node, dict):
        for k, v in node.items():
            if k == "$ref" and isinstance(v, str) and v.startswith("#/components/schemas/"):
                out.add(v.rsplit("/", 1)[1])
            else:
                collect_schema_refs(v, out)
    elif isinstance(node, list):
        for v in node:
            collect_schema_refs(v, out)


def dump(obj, indent):
    text = yaml.safe_dump(obj, allow_unicode=True, sort_keys=False, width=100,
                          default_flow_style=False)
    pad = " " * indent
    return "".join(pad + ln + "\n" if ln.strip() else "\n" for ln in text.rstrip("\n").split("\n"))


def build():
    v1 = yaml.safe_load(open(V1, encoding="utf-8"))
    # ⚠️ 撞名检查必须拿【去掉生成块之后】的 v2 来比 —— 否则第二次运行时,
    # 脚本会把自己上一次的产物当成冲突。(2026-09-08 第一次跑就踩到了。)
    v2 = yaml.safe_load(strip_generated(open(V2, encoding="utf-8").read()))

    paths = {p: b for p, b in v1["paths"].items() if p.startswith("/api/auth/")}
    if not paths:
        sys.exit("⛔ gateway.yaml 里没有 /api/auth/* —— 真理源变了, 先确认是不是有意的")
    rewrite(paths)

    # ⭐ 补上 v1 契约缺失的鉴权声明 (v1 的问题③)。
    # 公开路径显式标 security: [] ; 其余继承 v2 顶层的 bearerAuth。
    # ⇒ iOS 的中间件能【从契约本身】读出哪些端点不带 token,
    # ⛔ 不必再手写一份会过期的 publicOperations 硬编码清单。
    pub = public_paths()
    for p, item in paths.items():
        for method, op in item.items():
            if method not in ("get", "post", "put", "patch", "delete"):
                continue
            if p in pub:
                op["security"] = []
            # ⚠️ 不在这里写 security: [bearerAuth] —— 让它继承顶层。
            # 显式重复一遍的话, 顶层改了这里不会跟着改。

    # ⚠️ 传递闭包 —— 一个 schema 可能引用另一个, 只收一层会漏。
    names = set()
    collect_schema_refs(paths, names)
    while True:
        grown = set(names)
        for n in list(names):
            node = v1["components"]["schemas"].get(n)
            if node is not None:
                collect_schema_refs(node, grown)
        if grown == names:
            break
        names = grown

    schemas = {}
    v2_own = set(v2.get("components", {}).get("schemas", {}))
    for n in sorted(names - SHARED_SCHEMAS):
        node = v1["components"]["schemas"].get(n)
        if node is None:
            sys.exit(f"⛔ gateway.yaml 里找不到 schema {n}")
        # ⛔ 撞名会让 v2 自己的定义被悄悄覆盖 —— 当场炸掉, 别让它到运行时。
        if n in v2_own:
            sys.exit(f"⛔ schema 名冲突: {n} 在 v2 里已存在。"
                     f"要么把它加进 SHARED_SCHEMAS (语义相同), 要么在 v1 改名。")
        schemas[n] = node
    return dump(paths, 2), dump(schemas, 4)


def strip_generated(text):
    """删掉两个生成块的内容, 只留标记行 —— 供撞名检查用。"""
    for begin, end in ((PATHS_BEGIN, PATHS_END), (SCHEMAS_BEGIN, SCHEMAS_END)):
        i, j = text.index(begin), text.index(end)
        text = text[:i + len(begin)] + "\n" + text[j:]
    return text


def splice(text, begin, end, block):
    i, j = text.index(begin), text.index(end)
    return text[:i] + begin + "\n" + block + text[j:]


def main():
    check = "--check" in sys.argv
    paths_block, schemas_block = build()
    cur = open(V2, encoding="utf-8").read()
    for marker in (PATHS_BEGIN, PATHS_END, SCHEMAS_BEGIN, SCHEMAS_END):
        if marker not in cur:
            sys.exit(f"⛔ {V2} 缺标记行:\n{marker}")
    new = splice(cur, PATHS_BEGIN, PATHS_END, paths_block)
    new = splice(new, SCHEMAS_BEGIN, SCHEMAS_END, schemas_block)

    if check:
        if new != cur:
            sys.exit("⛔ gateway-v2.yaml 的 auth 生成块与 gateway.yaml 不一致。\n"
                     "   真理源是 gateway.yaml；跑 `python3 scripts/sync_auth_paths.py` 重新生成。")
        print("✅ auth 生成块与 gateway.yaml 一致")
        return
    if new != cur:
        open(V2, "w", encoding="utf-8").write(new)
        print(f"✅ 已同步 {len(yaml.safe_load(paths_block))} 条 auth path")
    else:
        print("✅ 无变化")


if __name__ == "__main__":
    main()
