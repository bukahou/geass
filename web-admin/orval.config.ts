/**
 * orval: 从后端 OpenAPI 契约生成后台的 API 类型与函数 (Spec-first, 与 web/ 同一条链)。
 *
 *   api/openapi/gateway.yaml ──┬──→ oapi-codegen → 后端 Go (gen/openapi)
 *                              └──→ orval        → 后台 TS (本配置)
 *
 * ⭐ 只生成后台用到的两个标签: admin-console (运营分析 / 缓存) 与 auth (登录)。
 *   契约一改, 后台在编译期就报错, ⛔ 不再手抄类型。
 * 底层 HTTP 走 src/api/client.ts 的 orvalMutator (token 注入 + 401 处理只在那一处)。
 *
 * 运行: npm run gen:api
 */
import { defineConfig } from "orval";

export default defineConfig({
  admin: {
    input: {
      target: "../api/openapi/gateway.yaml",
      filters: { tags: ["admin-console", "auth"] },
    },
    output: {
      mode: "tags-split",
      target: "src/api/generated/admin.ts",
      schemas: "src/api/generated/model",
      client: "axios-functions",
      clean: true,
      override: {
        mutator: { path: "src/api/client.ts", name: "orvalMutator" },
      },
    },
  },
});
