import { Suspense } from "react";
import { RecoveryView } from "@/components/auth/RecoveryView";

export default function RecoveryPage() {
  // ⚠️ useSearchParams (登录好之后回到哪) 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <RecoveryView />
    </Suspense>
  );
}
