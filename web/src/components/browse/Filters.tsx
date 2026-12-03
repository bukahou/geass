"use client";

/**
 * 卡片墙上方的筛选行: 题材胶囊、额外维度 (AV 的主演)、「只看 已完结 / 连载中」。
 * ⭐ 选项与数量都是后端给的 (⛔ 前端不排、不拆、不算); 选中状态写在网址里 (可分享、后退回到上一个)。
 * ⭐ 取不到要说出来并能重试: 题材是这一页的主要入口, 静默消失会被当成「没有题材」。
 */
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { Season } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionFailure, useSection } from "@/components/desk";
import { SEASONS } from "@/components/video/season";
import { ChipPanel } from "./ChipPanel";
import type { TypeSource } from "./domain";
import s from "./Browse.module.css";

export type HrefPatch = (patch: Record<string, string | null>) => string;

const TAG_LIMIT = 50;

export function TagChips({ src, sub, tag, href, tagPatch, aside }: { src: TypeSource; sub: string | null; tag: number | null; href: HrefPatch; tagPatch?: Record<string, string | null>; aside?: ReactNode }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(() => src.tags({ limit: TAG_LIMIT, sub: sub ?? undefined }));
  if (state.status === "failed") return <FilterFailure label={t("tagHeading")} onRetry={reload} />;
  if (state.status !== "loaded") return null;
  const tags = state.data.filter((tc) => tc.name);
  if (tags.length === 0) return aside ? <div className={s.bar}>{aside}</div> : null;
  return (
    <ChipPanel label={t("tagHeading")} count={tags.length} aside={aside}>
      <ScopeChip selected={tag === null} keepScroll href={href({ ...tagPatch, tag: null })}>
        {t("sub.all")}
      </ScopeChip>
      {tags.map((tc) => (
        <ScopeChip key={tc.id} selected={tag === tc.id} keepScroll href={href({ ...tagPatch, tag: String(tc.id) })} count={tc.count}>
          {tc.name}
        </ScopeChip>
      ))}
    </ChipPanel>
  );
}

/** 额外维度 (目前只有 AV 的主演): 后端按作品数排好, 前端不排、不拆、不算 */
export function FacetChips({ src, value, href }: { src: TypeSource; value: string | null; href: HrefPatch }) {
  const t = useTranslations("browse");
  const facet = src.facet!;
  const { state, reload } = useSection(facet.options);
  if (state.status === "failed") return <FilterFailure label={t(`facet.${facet.key}`)} onRetry={reload} />;
  if (state.status !== "loaded" || state.data.length === 0) return null;
  return (
    <ChipPanel label={t(`facet.${facet.key}`)} count={state.data.length}>
      <ScopeChip selected={value === null} keepScroll href={href({ [facet.key]: null })}>
        {t("sub.all")}
      </ScopeChip>
      {state.data.map((o) => (
        <ScopeChip key={o.value} selected={value === o.value} keepScroll href={href({ [facet.key]: o.value, tag: null })} count={o.count}>
          {o.value}
        </ScopeChip>
      ))}
    </ChipPanel>
  );
}

export function CompletedChips({ value, href }: { value: string | null; href: HrefPatch }) {
  const t = useTranslations("browse");
  const opts: [string | null, ReactNode][] = [
    [null, t("sub.all")],
    ["1", t("completed")],
    ["0", t("airing")],
  ];
  return (
    <div className={s.filters}>
      <b>{t("only")}</b>
      <ChipRow>
        {opts.map(([v, label]) => (
          <ScopeChip key={v ?? "all"} selected={value === v || (v === null && value !== "1" && value !== "0")} keepScroll href={href({ completed: v })}>
            {label}
          </ScopeChip>
        ))}
      </ChipRow>
    </div>
  );
}

function FilterFailure({ label, onRetry }: { label: string; onRetry: () => void }) {
  return (
    <div className={s.filters}>
      <b>{label}</b>
      <SectionFailure onRetry={onRetry} />
    </div>
  );
}

export function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}

export function parseSeason(raw: string | null): { year: number; season: Season } | null {
  const m = raw?.match(/^(\d{4})-(winter|spring|summer|autumn)$/);
  if (!m) return null;
  const season = m[2] as Season;
  return SEASONS.includes(season) ? { year: Number(m[1]), season } : null;
}

/** 改网址里的某几项 (其余保留) */
export function patchHref(base: string, params: URLSearchParams): HrefPatch {
  return (patch) => {
    const q = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v === null) q.delete(k);
      else q.set(k, v);
    }
    return `${base}?${q}`;
  };
}
