"use client";

/** 作品页的筛选: 范围 · 资料 · 看没看过 · 正在用的标签与搜索词 · 类型 (带数量)。每次改动都换地址, 并回到第 1 页。 */
import { useRouter } from "next/navigation";
import { X } from "lucide-react";
import type { AdminWorkGap, AdminWorkPage, AdminWorkScope } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, Seg, useMediaTypeLabel } from "@/components/desk";
import { worksHref, type WorksQuery } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { FIELD_NAME } from "../metadataFields";
import { hiddenName, useHidden } from "../workName";
import s from "./Works.module.css";

const SCOPES: { key: AdminWorkScope; label: string }[] = [
  { key: "public", label: "公开片库" },
  { key: "private", label: "私密空间" },
  { key: "all", label: "全部" },
];

const GAPS: { value: AdminWorkGap | ""; label: string }[] = [
  { value: "", label: "资料不限" },
  { value: "any", label: "资料不全" },
  { value: "tags", label: `没有${FIELD_NAME.tags}` },
  { value: "description", label: `没有${FIELD_NAME.description}` },
  { value: "releaseDate", label: `没有${FIELD_NAME.releaseDate}` },
  { value: "cover", label: `没有${FIELD_NAME.cover}` },
];

const WATCHED = [
  { value: "", label: "看没看过不限" },
  { value: "true", label: "有人看过" },
  { value: "false", label: "没人看过" },
];

export function WorksFilters({ page, query }: { page: AdminWorkPage; query: WorksQuery }) {
  const typeLabel = useMediaTypeLabel();
  const isHidden = useHidden();
  const { scope, tag, typeCounts, scopeTotal } = page;
  /** 改了条件就回到第 1 页 */
  const change = (over: WorksQuery) => worksHref({ ...query, page: undefined, ...over });
  // 标签名也跟着私密开关。一部都没列出来时不知道是哪一边的, 按私密处理
  const tagHidden = isHidden(page.items[0]?.private ?? scope !== "public");
  return (
    <div className={s.filters}>
      <div className={s.bar}>
        {/* 换范围时类型与标签作废: 它们属于原来那一边 */}
        <Seg label="范围" value={scope} items={SCOPES.map(({ key, label }) => ({ key, label, href: change({ scope: key, type: undefined, tag: undefined }) }))} />
        <Choice label="资料" value={query.missing ?? ""} options={GAPS} hrefOf={(missing) => change({ missing })} />
        <Choice label="看没看过" value={query.watched ?? ""} options={WATCHED} hrefOf={(watched) => change({ watched })} />
        {tag && (
          <ScopeChip keepScroll href={change({ tag: undefined })}>
            标签：{tagHidden ? hiddenName(tag.id) : tag.name}
            <X className={s.clear} aria-label="清除" />
          </ScopeChip>
        )}
        {query.q && (
          <ScopeChip keepScroll href={change({ q: undefined })}>
            <span className={s.keyword}>搜索：{query.q}</span>
            <X className={s.clear} aria-label="清除" />
          </ScopeChip>
        )}
      </div>
      <ChipRow label="类型">
        <ScopeChip keepScroll selected={!query.type} count={formatCount(scopeTotal)} href={change({ scope, type: undefined, tag: undefined })}>
          全部
        </ScopeChip>
        {typeCounts.map((t) => (
          <ScopeChip key={t.mediaType} keepScroll selected={query.type === t.mediaType} count={formatCount(t.count)} href={change({ scope, type: t.mediaType, tag: undefined })}>
            {adminTypeName(t.mediaType, typeLabel)}
          </ScopeChip>
        ))}
      </ChipRow>
    </div>
  );
}

function Choice({ label, value, options, hrefOf }: { label: string; value: string; options: { value: string; label: string }[]; hrefOf: (value: string) => string }) {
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
