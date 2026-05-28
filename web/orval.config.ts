/**
 * ========================================
 * orval 配置: 从后端 OpenAPI 契约生成前端 API 层
 * ========================================
 *
 * 一份契约喂两端 (Spec-first):
 *   api/openapi/gateway.yaml  ──┬──→ oapi-codegen → 后端 Go (gen/openapi)
 *                               └──→ orval        → 前端 TS (本配置)
 *
 * 生成内容:
 *   - 每个 OpenAPI tag 一个函数文件 (anime / drama / ...), 纯 axios 函数 (非 hooks, 契合 zustand)
 *   - DTO 类型 (model/)
 *   - 底层 HTTP 走 src/api/core/request.ts 的 orvalMutator (复用现有 token 注入 + 401 刷新)
 *
 * 运行: npm run gen:api
 */
import { defineConfig } from "orval";

export default defineConfig({
  geass: {
    input: "../api/openapi/gateway.yaml",
    output: {
      mode: "tags-split",                 // 按 tag 分文件 (anime.ts / drama.ts)
      target: "src/api/generated/geass.ts",
      schemas: "src/api/generated/model", // DTO 类型单独目录
      client: "axios-functions",          // 纯函数 (无 React Query/SWR hooks)
      clean: true,                         // 重生成前清空旧产物
      override: {
        // 所有生成函数底层走现有 axios 实例 (token 注入 + 401 刷新 + 裸 body 解包)
        mutator: {
          path: "src/api/core/request.ts",
          name: "orvalMutator",
        },
      },
    },
  },
});
