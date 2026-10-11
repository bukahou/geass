/**
 * ========================================
 * orval 配置: 从后端 OpenAPI 契约生成前端 API 层
 * ========================================
 *
 * 一份契约喂两端 (Spec-first):
 *   api/openapi/gateway-v2.yaml  ──┬──→ oapi-codegen → 后端 Go (gen/openapi/v2)
 *                                  └──→ orval        → 前端 TS (本配置)
 *
 * ⭐ Web 只吃 v2 (2026-09-30 改版裁定: 不留 v1 残留)。
 *   v1 契约已冻结, 仍在为 web-admin 等其他调用方服务, 与本站无关。
 *   /api/auth/* 由 scripts/sync_auth_paths.py 从 v1 机械同步进 v2 契约, 所以登录也在这里。
 *
 * 生成内容:
 *   - 每个 OpenAPI tag 一个函数文件, 纯 axios 函数 (非 hooks)
 *   - DTO 类型 (model/)
 *   - 底层 HTTP 走 src/api/core/request.ts 的 orvalMutator (token 注入 + 401 刷新)
 *
 * 运行: npm run gen:api
 */
import { defineConfig } from "orval";

export default defineConfig({
  geass: {
    input: "../api/openapi/gateway-v2.yaml",
    output: {
      mode: "tags-split",
      target: "src/api/v2/generated/geass.ts",
      schemas: "src/api/v2/generated/model",
      client: "axios-functions",
      clean: true,
      override: {
        // ⚠️ 刷新逻辑只能有一处 —— refresh token 是轮换的, 两处各刷一次第二次就被判重放
        mutator: {
          path: "src/api/core/request.ts",
          name: "orvalMutator",
        },
      },
    },
  },
});
