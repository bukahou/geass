// ESLint (flat config)。Next 16 去掉了 `next lint`, 改由 eslint 直接跑 Next 官方规则集。
import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    rules: {
      // ⚠️ 面向 React Compiler 的新规则, 与 web 同样先降为警告 (既有写法命中), 逐个改写后再升回错误;
      // ⛔ 不要为了消警告加 eslint-disable。
      "react-hooks/set-state-in-effect": "warn",
      "react-hooks/refs": "warn",
    },
  },
  // 生成物与构建产物不查: 生成物由 orval 产出, 改契约后重新生成, ⛔ 不手改
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", "src/api/generated/**"]),
]);
