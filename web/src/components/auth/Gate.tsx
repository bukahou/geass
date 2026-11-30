"use client";

/**
 * 登录页 / 登录回调 / 找不到页面共用的外框: 一张磨砂卡片, 背后是几部作品封面化开的光。
 * ⭐ 背后的封面取自主打位 (/browse/featured, 访客可调); 取不到就只有底色, ⛔ 不因此报错。
 */
import type { ReactNode } from "react";
import { getFeatured } from "@/api/v2/generated/browse/browse";
import { useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./Gate.module.css";

export function Gate({ children, bare }: { children: ReactNode; bare?: boolean }) {
  const { state } = useSection(async () => ((await getFeatured())?.items ?? []).map((x) => x.card.coverUrl).filter(Boolean).slice(0, 3));
  const covers = state.status === "loaded" ? state.data : [];
  return (
    <div className={cn(s.gate, bare && s.bare)}>
      {covers.map((url, i) => (
        <i key={url} className={cn(s.blob, [s.b1, s.b2, s.b3][i])} style={{ backgroundImage: `url("${url}")` }} aria-hidden />
      ))}
      <div className={s.card}>{children}</div>
    </div>
  );
}

export function Logo() {
  return (
    <span className={s.logo} aria-hidden>
      geass<i />
    </span>
  );
}

export { s as gateStyles };
