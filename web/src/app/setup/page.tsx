import { Suspense } from "react";
import { SetupView } from "@/components/auth/SetupView";

export default function SetupPage() {
  // ⚠️ useSearchParams (登录好之后回到哪) 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <SetupView />
    </Suspense>
  );
}
