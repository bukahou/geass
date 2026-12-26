"use client";

/**
 * 地址栏跟着隐私遮罩走 (怎么换见 coveredAddress.ts): 遮上就换成不带内容的, 揭开就放回真正的地址。
 * ⚠️ 用了 useSearchParams, 要包在 Suspense 里。
 */
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";
import { installAddressCover, realAddress, returnFromLogin, rewriteAddress } from "./coveredAddress";
import { useVeil } from "./veil";

export function AddressCover() {
  const revealed = useVeil((st) => st.revealed);
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams().toString();

  useEffect(() => {
    installAddressCover();
    returnFromLogin();
  }, []);

  useEffect(() => {
    // ⚠️ 看 store 里此刻的, 不看这次渲染时的: 刚打开页面时遮罩可能在同一轮里已经判定要显示
    const real = new URL(realAddress(), location.href);
    if (useVeil.getState().revealed && (real.pathname !== pathname || real.searchParams.toString() !== params)) {
      // 刷新或后退回到遮过的一条: 路由手里也是遮过的地址, 要重新打开真正的那一页
      router.replace(real.pathname + real.search, { scroll: false });
    } else rewriteAddress();
  }, [revealed, pathname, params, router]);

  return null;
}
