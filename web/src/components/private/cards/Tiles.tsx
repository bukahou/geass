"use client";

/**
 * 主演的人像图块与系列的一叠 —— 数据都来自 /browse/{type}/top-facets (名字、部数、配图、年份跨度都是后端给的)。
 *
 *   人像图块  竖的 (3:4.1), 配图是她最新一部的封面正面 (库里没有头像照片), 左下名字 + 部数
 *   系列一叠  最前面是第 1 卷的封面, 后面露出另外两卷 (压暗), 左上「6 卷」; 下面系列名 + 制作 · 年份跨度
 * ⭐ 点了去维度页 (facetHref)。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import type { FacetValueCount, MediaType } from "@/api/v2/generated/model";
import { Badge, SIZES, imageAttrs } from "@/components/desk";
import { facetHref } from "@/components/shell/routes";
import { JacketImage } from "./JacketImage";
import s from "./Cards.module.css";

export function PersonTile({ mediaType, field, item }: { mediaType: MediaType; field: string; item: FacetValueCount }) {
  const t = useTranslations("browse");
  return (
    <Link href={facetHref(mediaType, field, item.value)} className={s.person}>
      <JacketImage url={item.imageUrl ?? ""} alt={item.value} />
      <span>
        <b>{item.value}</b>
        <small>{t("worksN", { n: item.count })}</small>
      </span>
    </Link>
  );
}

/** 年份跨度「2019 – 2024」/「2021」; 不知道就不写 */
export function yearSpan(first?: number, last?: number): string {
  if (!first || !last) return "";
  return first === last ? String(first) : `${first} – ${last}`;
}

export function SeriesStack({ mediaType, item }: { mediaType: MediaType; item: FacetValueCount }) {
  const t = useTranslations("private.card");
  const [front = item.imageUrl ?? "", ...rest] = item.imageUrls ?? [];
  return (
    <Link href={facetHref(mediaType, "series", item.value)} className={s.stack}>
      <span className={s.pile}>
        {rest
          .slice(0, 2)
          .reverse()
          .map((u) => (
            <img key={u} {...imageAttrs(u, SIZES.poster)} alt="" aria-hidden loading="lazy" decoding="async" />
          ))}
        <span className={s.jframe}>
          <JacketImage url={front} alt={item.value} />
          <span className={s.tl}>
            <Badge tone="ink">{t("volumesN", { n: item.count })}</Badge>
          </span>
          <span className={s.go} aria-hidden>
            <Play fill="currentColor" strokeWidth={0} />
          </span>
        </span>
      </span>
      <b className={s.jt}>{item.value}</b>
      <span className={s.jm}>{[item.maker, yearSpan(item.firstYear, item.lastYear)].filter(Boolean).join(" · ")}</span>
    </Link>
  );
}
