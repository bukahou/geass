"use client";

/**
 * 作品页底部的「相关作品」—— 后端给的分组 (同一季度 / 同一工作室 / 同题材 …) 并排往下排。
 *
 * ⭐ 分组本身、分组顺序、每组放哪些作品【全部由后端决定】, 前端不筛不排。
 * ⭐ 卡的样子取自领域配置 (CardShape, 与片架 / 网格同一份): 电影 / 剧集横版卡, AV / 里番 / 3D / 短片按封面原比例,
 *   动画竖版。一组超过 3 张横的或 5 张竖的就独占一行、可左右翻; 少的几组并排。
 *   ⚠️ 相关作品永远不跨类型 (契约), 所以整组用这一页作品的那一种卡。
 * ⭐ 分组标题按 key 翻译 (后端的 label 是中文); 维度是国家时, 值是地区码 ⇒ 按界面语言显示地区名。
 * ⚠️ 单独一次请求 (首屏不必等推荐算完); 加载中不占位 (它在页底), 失败只在这一块说、只重试这一块。
 */
import Link from "next/link";
import { useEffect, useRef, useState, type RefObject } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ChevronLeft, ChevronRight } from "lucide-react";
import type { MediaCard, RelatedGroup, RelatedResponse } from "@/api/v2/generated/model";
import type { CardShape } from "@/components/browse/domain";
import { ShapedCard } from "@/components/browse/ShapedCard";
import { SectionFailure, Shelf, smoothOrInstant, type SectionState } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useCardMarks } from "@/components/me/useCardMarks";
import { facetHref, workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts } from "@/components/video/cardSubtitle";
import { displayName } from "@/components/desk/displayName";
import s from "./Related.module.css";

export function RelatedFlow({ id, shape, state, onRetry }: { id: string; shape: CardShape; state: SectionState<RelatedResponse | undefined>; onRetry: () => void }) {
  const t = useTranslations("work");
  if (state.status === "loading") return null;
  if (state.status === "failed")
    return (
      <section id={id} className={s.rel}>
        <h2>{t("nav.related")}</h2>
        <SectionFailure onRetry={onRetry} />
      </section>
    );
  const groups = (state.data?.groups ?? []).filter((g) => g.items.length > 0);
  if (!groups.length) return null;
  return (
    <section id={id} className={s.rel}>
      <h2>{t("nav.related")}</h2>
      <div className={s.flow}>
        {groups.map((g) => (
          <Group key={g.key} group={g} shape={shape} />
        ))}
      </div>
    </section>
  );
}

function Group({ group: g, shape }: { group: RelatedGroup; shape: CardShape }) {
  const t = useTranslations("work");
  const tb = useTranslations("browse");
  const ts = useTranslations("state");
  const locale = useLocale();
  const mark = useCardMarks(g.items);
  const box = useRef<HTMLDivElement>(null);
  const many = g.items.length > (shape === "poster" ? 5 : 3);
  const fieldLabel = t.has(`facet.${g.facet.field}`) ? t(`facet.${g.facet.field}`) : undefined;
  const value = g.facet.field === "country" ? displayName(g.value, "region", locale) : g.value;
  const { edges, page } = useRailPaging(box, many);
  const card = (c: MediaCard) => (
    <Link href={workHref(c.mediaType, c.mediaId)}>
      <ShapedCard shape={shape} card={c} subtitle={cardSubtitleParts(c, tb)} stat={cardStat(c, tb)} badge={mark(c)} />
    </Link>
  );
  return (
    <div ref={box} className={cn(s.group, many && s.full)}>
      <div className={s.head}>
        <b>{t.has(`related.${g.key}`) ? t(`related.${g.key}`) : g.label}</b>
        <span>{value}</span>
        <Link href={facetHref(g.facet.mediaType, g.facet.field, g.facet.value, fieldLabel)}>
          {t("all")}
          <ChevronRight />
        </Link>
        {many && (
          <span className={s.arrows}>
            <button type="button" onClick={() => page(-1)} disabled={edges.start} aria-label={ts("prev")}>
              <ChevronLeft />
            </button>
            <button type="button" onClick={() => page(1)} disabled={edges.end} aria-label={ts("next")}>
              <ChevronRight />
            </button>
          </span>
        )}
      </div>
      {many ? (
        <Shelf items={g.items} landscape={shape === "landscape"} mediaType={g.facet.mediaType} itemKey={(c) => `${c.mediaType}-${c.mediaId}`} renderItem={card} label={g.label} />
      ) : (
        <ul className={cn(s.few, s[shape])}>
          {g.items.map((c) => (
            <li key={`${c.mediaType}-${c.mediaId}`}>{card(c)}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

/**
 * 一排可翻的卡: 左右钮一次翻 86% 一屏 (与 ShelfRow 同一个手感); 滚到头时那一侧的钮变灰 ——
 * 一个点了没反应的按钮比没有更糟。
 */
function useRailPaging(box: RefObject<HTMLElement | null>, on: boolean) {
  const [edges, setEdges] = useState({ start: true, end: false });
  useEffect(() => {
    const el = box.current?.querySelector<HTMLElement>("[data-rail]");
    if (!on || !el) return;
    // ⚠️ 留 1px 容差: 高分屏上 scrollLeft 是小数
    const measure = () => setEdges({ start: el.scrollLeft <= 1, end: el.scrollLeft + el.clientWidth >= el.scrollWidth - 1 });
    measure();
    el.addEventListener("scroll", measure, { passive: true });
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => {
      el.removeEventListener("scroll", measure);
      ro.disconnect();
    };
  }, [on, box]);
  const page = (dir: 1 | -1) => {
    const el = box.current?.querySelector<HTMLElement>("[data-rail]");
    el?.scrollBy({ left: dir * el.clientWidth * 0.86, behavior: smoothOrInstant() });
  };
  return { edges, page };
}
