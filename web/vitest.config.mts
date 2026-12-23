// 单元测试 (vitest): 纯函数, 以及服务端画出来的网页原文 (.tsx), node 环境即可。路径别名与 tsconfig 的 "@/*" 一致。
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  test: { include: ["src/**/*.test.{ts,tsx}", "*.test.ts"], environment: "node" },
});
