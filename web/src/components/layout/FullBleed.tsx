/**
 * 全局破出容器 — "沉浸式 Hero" 能力的唯一来源。
 *
 * Layout 对所有页面统一 pt-16 (让出顶栏) + lg:pl-44 (让出侧栏), 不做任何路由判断;
 * 需要全屏沉浸的组件 (HeroShowcase / HeroBanner / 未来任何大图头) 用本容器包裹,
 * 即自动: 顶穿透明顶栏 (-mt-16) + 破出左侧导航 (lg:-ml-44), 两个浮层盖在图上。
 *
 * 新页面要沉浸 Hero = 直接用带 FullBleed 的组件, Layout/路由零改动。
 */
import { ReactNode } from "react";

export function FullBleed({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div className={`-mt-16 lg:-ml-44 lg:w-[calc(100%+11rem)] ${className}`}>
      {children}
    </div>
  );
}
