// ESLint (flat config)。Next 16 去掉了 `next lint`, 改由 eslint 直接跑 Next 官方规则集。
import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    rules: {
      // ⚠️ 这两条是面向 React Compiler 的新规则, 现有代码里有 12 处既有写法命中
      // (effect 里同步 setState、渲染期读写 ref 的「最新值」写法)。先降为警告、在 CI 里可见,
      // 逐个改写后再升回错误 —— ⛔ 不要为了消警告加 eslint-disable。
      "react-hooks/set-state-in-effect": "warn",
      "react-hooks/refs": "warn",
    },
  },
  // 生成物与构建产物不查: 生成物由 orval 产出, 改契约后重新生成, ⛔ 不手改
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", "src/api/v2/generated/**"]),
]);
