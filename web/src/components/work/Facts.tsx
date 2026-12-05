"use client";

/**
 * 右列常驻的「资料」卡。
 *
 * ⭐ 行从后端的 detail.info 来, 【顺序与有无都照后端】, ⛔ 不自己挑行、不排序。
 *   行名按 key 取本地化文案 (认不出的 key 整行跳过, 契约要求; 同一个 key 在某一类下叫法不同的, 在 infoOf.<类型> 里另写); 值按 kind 读成人话 (见 format.ts);
 *   facetField 有值的行, 每个取值都能点进维度结果页; href 是站外链接 (IMDb)。
 * ⚠️ 过渡: 后端还没给 info 时用 detail.facets 画 (只有工作室 / 导演 / 主演 / 国家这类可点的维度), 标签不放这里 (在简介下面)。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import type { DetailInfoRow, MediaDetail } from "@/api/v2/generated/model";
import { useFacetName } from "@/components/browse/facetName";
import { facetHref } from "@/components/shell/routes";
import {formatInfoValue } from "./format";
import { displayName } from "@/components/desk/displayName";
import s from "./WorkBody.module.css";

interface Row {
  key: string;
  label: string;
  value: ReactNode;
}

/** 资料行 —— 没有可画的行时返回空数组 (调用方据此决定右列在不在) */
export function useFactRows(detail: MediaDetail): Row[] {
  const t = useTranslations("work");
  const locale = useLocale();
  const { card } = detail;
  const facetName = useFacetName();
  const facetLabel = (field: string, fallback?: string) => (t.has(`facet.${field}`) ? facetName(card.mediaType, field) : (fallback ?? field));

  if (!detail.info) {
    return detail.facets
      .filter((f) => f.field !== "tag" && f.value)
      .map((f) => ({
        key: f.field,
        label: facetLabel(f.field, f.label),
        value: joinLinks(
          (f.values?.length ? f.values : [f.value]).map((v) => ({
            text: f.field === "country" ? displayName(v, "region", locale) : v,
            href: facetHref(card.mediaType, f.field, v, facetLabel(f.field, f.label)),
          })),
          t("listSep"),
        ),
      }));
  }

  const text = (r: DetailInfoRow, v: string) =>
    formatInfoValue(r.kind, v, { t, locale, count: t.has(`count.${r.key}`) ? (n) => t(`count.${r.key}`, { n }) : undefined });
  return detail.info
    .filter((r) => t.has(`info.${r.key}`))
    .map((r) => {
      const values = r.values?.length ? r.values : [r.value];
      let value: ReactNode;
      if (r.href) {
        value = (
          <a href={r.href} target="_blank" rel="noopener noreferrer">
            {text(r, r.value)} ↗
          </a>
        );
      } else if (r.kind === "rating") {
        value = (
          <>
            <b>{text(r, r.value)}</b>
            <small> / 10</small>
          </>
        );
      } else if (r.facetField) {
        const field = r.facetField;
        value = joinLinks(
          values.map((v) => ({ text: text(r, v), href: facetHref(card.mediaType, field, v, facetLabel(field)) })),
          t("listSep"),
        );
      } else {
        value = values.map((v) => text(r, v)).join(t("listSep"));
      }
      // 集数的连载状态看卡片 (契约: episodes 行只给数, 状态在 card.isCompleted)
      if (r.key === "episodes" && card.isCompleted !== undefined) value = `${text(r, r.value)} · ${t(card.isCompleted ? "completed" : "airing")}`;
      const own = `infoOf.${card.mediaType}.${r.key}`;
      return { key: r.key, label: t.has(own) ? t(own) : t(`info.${r.key}`), value };
    });
}

function joinLinks(items: { text: string; href: string }[], sep: string): ReactNode {
  return items.map((it, i) => (
    <span key={it.href}>
      {i > 0 && sep}
      <Link href={it.href}>{it.text}</Link>
    </span>
  ));
}

export function Facts({ rows }: { rows: Row[] }) {
  const t = useTranslations("work");
  return (
    <div className={s.facts}>
      <h2>{t("facts")}</h2>
      <dl>
        {rows.map((r) => (
          <div key={r.key} className={s.fact}>
            <dt>{r.label}</dt>
            <dd>{r.value}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
