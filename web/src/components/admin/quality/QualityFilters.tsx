"use client";

/** 画质页的筛选: 哪一栏 (带数量) · 清晰度 · 1080p 的码率线 · 排序。每次改动都换地址, 并回到第 1 页。 */
import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";
import type { AdminBitrateLine, AdminLowReason, AdminQualityPage, AdminQualitySort, AdminQualityState } from "@/api/v2/generated/model";
import { Seg } from "@/components/desk";
import { qualityHref, type QualityQuery } from "../adminPath";
import { Choice } from "../Choice";
import { formatCount } from "../format";
import { MARK_NAME } from "./qualityMarks";
import s from "./Quality.module.css";

const STATES: { key: AdminQualityState; label: string }[] = [
  { key: "pending", label: "没处理" },
  { key: "replace", label: MARK_NAME.replace },
  { key: "accepted", label: MARK_NAME.accepted },
  { key: "short", label: "少了一截" },
  { key: "unmeasured", label: "还没量" },
  { key: "all", label: "全部" },
];

const LOW: { value: AdminLowReason; label: string }[] = [
  { value: "sd", label: "480p 及以下" },
  { value: "hd", label: "720p" },
  { value: "bitrate", label: "1080p 但码率低" },
];

const SORTS: { value: AdminQualitySort; label: string }[] = [
  { value: "worst", label: "最差的在前" },
  { value: "watchedSeconds", label: "看得最多的在前" },
  { value: "addedAt", label: "最近入库的在前" },
];

export function QualityFilters({ page, query }: { page: AdminQualityPage; query: QualityQuery }) {
  const { state, counts, bitrateLine } = page;
  /** 改了条件就回到第 1 页; 默认值不写进地址 */
  const change = (over: { [K in keyof QualityQuery]?: string | number }) => qualityHref({ ...query, page: undefined, ...over });
  // 「少了一截」「还没量」与清晰度无关; 音频没有清晰度
  const byClarity = state !== "short" && state !== "unmeasured" && query.type !== "voice";
  return (
    <div className={s.bar}>
      <Seg
        label="处理到哪了"
        value={state}
        items={STATES.filter((it) => it.key !== "unmeasured" || counts.unmeasured > 0 || state === "unmeasured").map(({ key, label }) => ({
          key,
          label: `${label} ${formatCount(counts[key])}`,
          href: change({ state: key === "pending" ? undefined : key, low: undefined }),
        }))}
      />
      {byClarity && (
        <>
          <Choice
            label="清晰度"
            value={query.low ?? ""}
            options={[{ value: "", label: state === "pending" ? "偏低的都要" : "清晰度不限" }, ...LOW]}
            hrefOf={(low) => change({ low })}
          />
          <BitrateLine line={bitrateLine} hrefOf={(line) => change({ line: Number(line) === bitrateLine.default ? undefined : line })} />
        </>
      )}
      {state !== "unmeasured" && <Choice label="排序" value={page.sort} options={SORTS} hrefOf={(sort) => change({ sort: sort === "worst" ? undefined : sort })} />}
    </div>
  );
}

/**
 * 「1080p 低于多少算偏低」。默认值与范围都由后端给; 超出范围时由浏览器提示, 不换地址。清空 = 用默认的。
 * ⚠️ 用原生的 change 事件 (回车、离开、点上下箭头时才触发): React 的 onChange 每敲一个数字就触发, 会一路换地址。
 */
function BitrateLine({ line, hrefOf }: { line: AdminBitrateLine; hrefOf: (line: string) => string }) {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const el = input.current;
    if (!el) return;
    const onChange = () => {
      const { rangeUnderflow, rangeOverflow, badInput } = el.validity;
      if (rangeUnderflow || rangeOverflow || badInput) el.reportValidity();
      else router.push(hrefOf(el.value), { scroll: false });
    };
    el.addEventListener("change", onChange);
    return () => el.removeEventListener("change", onChange);
  });
  // 从别处改了地址 (后退、清空筛选) 时跟着变; 不重建输入框, 焦点还在
  useEffect(() => {
    if (input.current) input.current.value = String(line.value);
  }, [line.value]);
  return (
    <label className={s.line}>
      1080p 低于
      <input ref={input} type="number" inputMode="numeric" defaultValue={line.value} min={line.min} max={line.max} step={line.step} aria-label="码率线，单位 k" />k 算偏低
    </label>
  );
}
