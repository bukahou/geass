"use client";

/** 筛选用的下拉: 选一项就换地址 (筛选写在地址里) */
import { useRouter } from "next/navigation";
import s from "./Choice.module.css";

export function Choice({ label, value, options, hrefOf }: { label: string; value: string; options: { value: string; label: string }[]; hrefOf: (value: string) => string }) {
  const router = useRouter();
  return (
    <select className={s.select} aria-label={label} value={value} onChange={(e) => router.push(hrefOf(e.target.value), { scroll: false })}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}
