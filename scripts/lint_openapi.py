#!/usr/bin/env python3
"""契约结构体检 —— 抓【Go 侧不会报、iOS 侧生不出来】的那一类错。

# ⭐ 为什么需要它 (2026-09-08 实测出来的教训)

`gateway-v2.yaml` 里有一行:

    '204': { description: 已收藏 (重复添加也是 204, 幂等) }

flow mapping (`{ }`) 里【未加引号】的值含逗号, YAML 就在逗号处断开, 解析成:

    {description: "已收藏 (重复添加也是 204", "幂等)": None}

多出来一个键 `幂等)`, 于是这个 Response 既不是合法 Response 也不是 $ref。
swift-openapi-generator 直接拒绝, 整份契约【一行代码都生成不出来】。

⚠️⚠️ 而 Go 侧【完全不报】: kin-openapi 对多余键宽容, oapi-codegen 照常产出。
⇒ 所以"产物逐字节相同"这个判据【验证不了契约是否合法】—— 它只验证了产物没变。
这一处正是这样一路进的 dev。

⚠️ 更值得记的是数量: iOS 报的是【一处】(唯一让他们生成失败的那处),
实际全文扫出来是【五处】—— 另外四处把 schema 的 description 悄悄截断了一半,
不影响生成, 所以没人会发现。⇒ 按症状找只能找到症状, 要按【类】扫。

# 检查项

1. null 值键 —— 上述逗号断裂的通用症状 (⭐ 不限于 responses, 全文档扫)
2. responses 的每一项必须是 $ref, 或含 description 的对象
"""
import sys
import yaml

FILES = ["api/openapi/gateway.yaml", "api/openapi/gateway-v2.yaml"]


def walk_none(node, path=""):
    """找值为 null 的键 —— 逗号断裂后, 断出来的后半段就是这个形状。"""
    bad = []
    if isinstance(node, dict):
        for k, v in node.items():
            p = f"{path}.{k}"
            if v is None:
                bad.append(p)
            bad += walk_none(v, p)
    elif isinstance(node, list):
        for i, v in enumerate(node):
            bad += walk_none(v, f"{path}[{i}]")
    return bad


def check_responses(doc):
    """responses 的每一项要么是 $ref, 要么是含 description 的 Response。"""
    bad = []
    for path, item in (doc.get("paths") or {}).items():
        for method, op in (item or {}).items():
            if not isinstance(op, dict) or "responses" not in op:
                continue
            for code, resp in (op["responses"] or {}).items():
                where = f"{method.upper()} {path} → {code}"
                if not isinstance(resp, dict):
                    bad.append(f"{where}: 不是对象")
                elif "$ref" not in resp and "description" not in resp:
                    bad.append(f"{where}: 既没有 $ref 也没有 description")
                elif "$ref" not in resp and set(resp) - {"description", "content", "headers", "links"}:
                    extra = sorted(set(resp) - {"description", "content", "headers", "links"})
                    bad.append(f"{where}: 有多余的键 {extra} (多半是未加引号的逗号断出来的)")
    return bad


def lint(path):
    with open(path, encoding="utf-8") as f:
        doc = yaml.safe_load(f)
    problems = [f"null 值键: {p}" for p in walk_none(doc)] + check_responses(doc)
    return problems


def main():
    # ⛔ 阳性对照: 先确认这套检查【抓得住】已知的坏形状。
    # 一个永远返回"干净"的检查器比没有检查器更糟 —— 它会让人相信已经查过了。
    probe = yaml.safe_load(
        "paths:\n  /p:\n    get:\n      responses:\n"
        "        '204': { description: 甲 (乙, 丙) }\n"
    )
    if not (walk_none(probe) and check_responses(probe)):
        sys.exit("⛔ 阳性对照失败: 检查器认不出已知的坏形状, 本次结果一律不算数")

    failed = False
    for path in FILES:
        problems = lint(path)
        if problems:
            failed = True
            print(f"⛔ {path}: {len(problems)} 处")
            for p in problems:
                print(f"   {p}")
        else:
            print(f"✅ {path}")
    if failed:
        print("\n⚠️ flow mapping (`{ }`) 里的值只要含逗号、冒号或引号, 就必须自己加引号:")
        print("   ⛔ { description: 已收藏 (重复添加也是 204, 幂等) }")
        print("   ✅ { description: '已收藏 (重复添加也是 204, 幂等)' }")
        sys.exit(1)


if __name__ == "__main__":
    main()
