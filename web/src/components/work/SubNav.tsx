"use client";

/**
 * 页内导航 —— 头图下面吸顶的一条: 选集 / 简介 / 演职员 / 剧照 / 相关作品 (带数量; 没有的那段不出现)。
 * ⭐ 点了滚到那一段; 滚动时高亮当前这一段 (最后一个上沿已经滚过导航条的段)。
 * ⚠️ 判定线 = 顶栏高 (--top, 窄屏两行更高) + 导航条自己的高度, 每次现量, ⛔ 不写死像素。
 */
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { smoothOrInstant } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./WorkBody.module.css";

export interface SubNavItem {
  id: string;
  label: string;
  count?: number;
}

export function SubNav({ items }: { items: SubNavItem[] }) {
  const t = useTranslations("work");
  const bar = useRef<HTMLElement>(null);
  const [active, setActive] = useState(items[0]?.id);
  const [stuck, setStuck] = useState(false);
  const ids = items.map((it) => it.id).join(",");

  useEffect(() => {
    const list = ids.split(",").filter(Boolean);
    const spy = () => {
      const el = bar.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      setStuck(rect.top <= parseFloat(getComputedStyle(el).top) + 0.5);
      const line = rect.bottom + 24;
      let on = list[0];
      for (const id of list) {
        const el = document.getElementById(id);
        if (el && el.getBoundingClientRect().top < line) on = id;
      }
      // 滚到页底时最后一段可能永远够不到判定线: 那时就算最后一段
      if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) on = list[list.length - 1];
      setActive(on);
    };
    spy();
    window.addEventListener("scroll", spy, { passive: true });
    window.addEventListener("resize", spy);
    return () => {
      window.removeEventListener("scroll", spy);
      window.removeEventListener("resize", spy);
    };
  }, [ids]);

  if (items.length === 0) return null;
  return (
    <nav ref={bar} className={cn(s.subnav, stuck && s.stuck)} aria-label={t("nav.label")}>
      {/* ⚠️ 毛玻璃只在吸顶时开、横向滚动放在里层: 不吸顶时开着 backdrop-filter, Chromium 有时整条画不出来 (底下压着模糊的头图) */}
      <div className={s.subnavIn}>
        {items.map((it) => (
          <button
            key={it.id}
            type="button"
            className={cn(it.id === active && s.on)}
            aria-current={it.id === active ? "true" : undefined}
            onClick={() => document.getElementById(it.id)?.scrollIntoView({ behavior: smoothOrInstant(), block: "start" })}
          >
            {it.label}
            {it.count !== undefined && <small>{it.count}</small>}
          </button>
        ))}
      </div>
    </nav>
  );
}
