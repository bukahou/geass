#!/usr/bin/env python3
"""plan_release.py 的路径规则与 Go 服务的实际依赖对账。

规则是手写的, 依赖是编译器说了算: 某个服务 import 了一个包, 而规则里没有它,
那个包改了这个服务就不重建 —— 线上静默跑旧代码, 没有任何报错。
所以用 `go list -deps ./cmd/<服务>` 的结果逐个核对, 两个方向都查:
  - 依赖到的本仓包, 改了必须触发该服务重建 (漏建)
  - 服务自己的规则, 必须对应至少一个依赖到的包 (多写的规则会造成无谓的重建, 也说明规则已过时)

运行 (仓库根目录): python3 -m unittest discover -s .github/scripts -p 'test_*.py'
需要 go 在 PATH 里 (或用环境变量 GO 指定)。
"""

from __future__ import annotations

import fnmatch
import importlib.util
import os
import subprocess
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
MODULE = "github.com/bukahou/geass"

_spec = importlib.util.spec_from_file_location("plan_release", os.path.join(HERE, "plan_release.py"))
plan_release = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(plan_release)

GO_SERVICES = [svc for svc in plan_release.FILTERS if svc not in plan_release.FRONTENDS]


def module_deps(svc: str) -> list[str]:
    """服务依赖到的本仓包目录 (相对仓库根), 含 cmd/<服务> 自己。"""
    out = subprocess.run(
        [os.environ.get("GO", "go"), "list", "-deps", f"./cmd/{svc}"],
        cwd=ROOT, capture_output=True, text=True, check=True,
    )
    prefix = MODULE + "/"
    return sorted(p[len(prefix):] for p in out.stdout.split() if p.startswith(prefix))


def file_in(pkg_dir: str) -> str:
    """包目录里的一个代表文件 (规则按文件路径匹配)。"""
    return f"{pkg_dir}/x.go"


class RulesMatchGoDeps(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.deps = {svc: module_deps(svc) for svc in GO_SERVICES}

    def test_每个依赖到的包改了都会重建该服务(self) -> None:
        for svc, deps in self.deps.items():
            missing = [d for d in deps if not plan_release.matches(svc, file_in(d))]
            with self.subTest(svc=svc):
                self.assertEqual(missing, [], f"{svc} 依赖这些包, 但规则里没有 (改了不会重建)")

    def test_服务自己的规则都对应实际依赖(self) -> None:
        for svc, deps in self.deps.items():
            _, own = plan_release.FILTERS[svc]
            stale = [g for g in own if not any(fnmatch.fnmatchcase(file_in(d), g) for d in deps)]
            with self.subTest(svc=svc):
                self.assertEqual(stale, [], f"{svc} 的这些规则没有对应的依赖 (规则过时或多写)")

    def test_cmd下的服务都在规则里(self) -> None:
        cmds = {d for d in os.listdir(os.path.join(ROOT, "cmd")) if os.path.isdir(os.path.join(ROOT, "cmd", d))}
        cmds.discard("devstack")  # 本地多进程启动器, 不出镜像
        self.assertEqual(sorted(cmds), sorted(GO_SERVICES))


class SharedPathsRebuildAllGoServices(unittest.TestCase):
    """pkg/、构建方式 (Dockerfile / release.yml)、依赖清单改了, 8 个 Go 服务都要重建, 前端不动。"""

    PATHS = [
        "pkg/rpcerror/rpcerror.go",
        "pkg/otel/otel.go",
        "pkg/gormdb/slog_logger.go",
        "deploy/docker/Dockerfile",
        ".github/workflows/release.yml",
        "go.mod",
        "go.sum",
    ]

    def test_共享路径触发全部Go服务(self) -> None:
        for path in self.PATHS:
            with self.subTest(path=path):
                self.assertEqual([s for s in GO_SERVICES if not plan_release.matches(s, path)], [])
                self.assertEqual([s for s in plan_release.FRONTENDS if plan_release.matches(s, path)], [])


if __name__ == "__main__":
    unittest.main()
