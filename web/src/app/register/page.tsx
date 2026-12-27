import { Suspense } from "react";
import { RegisterView } from "@/components/auth/RegisterView";

export default function RegisterPage() {
  // ⚠️ useSearchParams (登录好之后回到哪) 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <RegisterView />
    </Suspense>
  );
}
