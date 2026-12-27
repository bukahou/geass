import { Suspense } from "react";
import { LoginView } from "@/components/auth/LoginView";

export default function LoginPage() {
  // ⚠️ useSearchParams (登录好之后回到哪) 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <LoginView />
    </Suspense>
  );
}
