"use client";

/**
 * 一组可换行的筛选胶囊 (题材 / 主演): 默认只露两行, 超出时给「展开全部」。
 *
 * ⚠️ "超不超出"是量出来的 (scrollHeight > 可见高度), ⛔ 不按个数猜 —— 名字长短不一, 同样 12 个有时一行有时两行。
 */
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ChipRow } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./Browse.module.css";

/** aside: 同一行最右边再放的东西 (如私密分类的「最新发布 / 最新入库」) */
export function ChipPanel({ label, count, aside, children }: { label: string; count: number; aside?: ReactNode; children: ReactNode }) {
  const t = useTranslations("browse");
  const box = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [overflows, setOverflows] = useState(false);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollHeight > el.clientHeight + 1);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [count]);
  return (
    <div className={s.filters}>
      <b>{label}</b>
      <div className={s.panel}>
        <div ref={box} className={cn(!open && s.clip)}>
          <ChipRow label={label}>{children}</ChipRow>
        </div>
        {(overflows || open) && (
          <button type="button" className={s.toggle} onClick={() => setOpen((v) => !v)} aria-expanded={open}>
            {open ? t("collapse") : t("expand", { n: count })}
          </button>
        )}
      </div>
      {aside && <div className={s.aside}>{aside}</div>}
    </div>
  );
}
