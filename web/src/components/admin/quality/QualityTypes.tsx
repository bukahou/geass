"use client";

/** 每一类有多少部偏低 (大数字), 点了只看那一类。横条是各种偏低与够清楚的比例。 */
import Link from "next/link";
import type { AdminQualityPage, AdminQualityStat, MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { qualityHref, type QualityQuery } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { Panel } from "../Panel";
import s from "./Quality.module.css";

const PARTS: { key: "lowBitrate" | "hd" | "sd" | "good" | "unmeasured"; label: string; color: string }[] = [
  { key: "lowBitrate", label: "1080p 但码率低", color: "var(--q-low)" },
  { key: "hd", label: "720p", color: "var(--warn)" },
  { key: "sd", label: "480p 及以下", color: "var(--danger)" },
  { key: "good", label: "够清楚", color: "var(--c-mute)" },
  { key: "unmeasured", label: "还没量", color: "var(--line2)" },
];

export function QualityTypes({ page, query }: { page: AdminQualityPage; query: QualityQuery }) {
  const typeLabel = useMediaTypeLabel();
  const { overall, types, audioLineK } = page;
  const parts = PARTS.filter((p) => p.key !== "unmeasured" || overall.unmeasured > 0);
  // 音频没有清晰度可筛, 换到那一类时去掉这个条件, 免得筛成空的
  const hrefOf = (type?: MediaType) => qualityHref({ ...query, type, page: undefined, low: type === "voice" ? undefined : query.low });
  return (
    <Panel flush className={s.types}>
      <nav className={s.typeGrid} aria-label="类型">
        <TypeCell name="全部" stat={overall} href={hrefOf()} current={!query.type} parts={parts} />
        {types.map((t) => (
          <TypeCell
            key={t.mediaType}
            name={adminTypeName(t.mediaType, typeLabel)}
            stat={t.stat}
            href={hrefOf(t.mediaType)}
            current={query.type === t.mediaType}
            parts={t.mediaType === "voice" ? parts.map((p) => (p.key === "lowBitrate" ? { ...p, label: `低于 ${audioLineK} k` } : p)) : parts}
          />
        ))}
      </nav>
      <p className={s.legend}>
        {parts.map((p) => (
          <span key={p.key}>
            <i style={{ background: p.color }} />
            {p.label}
          </span>
        ))}
        <span className={s.dim}>大数字是画质偏低的</span>
      </p>
    </Panel>
  );
}

function TypeCell({ name, stat, href, current, parts }: { name: string; stat: AdminQualityStat; href: string; current: boolean; parts: typeof PARTS }) {
  const shown = parts.filter((p) => stat[p.key] > 0);
  const detail = shown.map((p) => `${p.label} ${formatCount(stat[p.key])}`).join("，");
  return (
    <Link href={href} scroll={false} aria-current={current ? "true" : undefined} title={detail || undefined}>
      <span>{name}</span>
      <small>共 {formatCount(stat.total)}</small>
      <b>
        {formatCount(stat.low)}
        <span className={s.srOnly}> 部偏低</span>
      </b>
      <span className={s.split} aria-hidden>
        {shown.map((p) => (
          <i key={p.key} style={{ flex: stat[p.key], background: p.color }} />
        ))}
      </span>
    </Link>
  );
}
