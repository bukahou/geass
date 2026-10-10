"use client";

/**
 * 相关推荐 (播放页右栏) —— 后端给的分组照单渲染: 每组竖排 6 张小卡 + 「全部 ›」(进维度结果页)。
 *
 * ⭐ 分组、顺序、每组放哪些作品【全部由后端决定】, 前端不筛不排。
 * ⭐ 组标题按 key 翻译, 翻译表没有的新 key 退回后端 label (后端先加了一种分组、前端没跟上时不至于显示一串键名)。
 * ⚠️ 单独一次请求 (首屏不必等推荐算完); 没有任何分组时一行说明 (小库里凑不出第二部时整组不出现)。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { DeskCover, coverAspect, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { facetHref, workHref } from "@/components/shell/routes";
import { cardSubtitle } from "@/components/video/cardSubtitle";

export function RelatedPanel({ load }: { mediaType: MediaType; load: () => Promise<RelatedResponse> }) {
  const t = useTranslations("work");
  const b = useTranslations("browse");
  const { state } = useSection(load);
  if (state.status === "loading") return <div className="skeleton h-64 rounded-card" />;
  if (state.status === "failed") return null;
  const groups = (state.data?.groups ?? []).filter((g) => g.items.length > 0);
  if (groups.length === 0) return <p className="text-caption text-faint">{t("noRelated")}</p>;
  return (
    <>
      {groups.map((g) => (
        <section key={g.key} className="w-panel lift">
          <header className="w-panel-head">
            <h2>{t.has(`related.${g.key}`) ? t(`related.${g.key}`) : g.label}</h2>
            <span className="min-w-0 truncate text-card-sub text-faint">{g.value}</span>
            <span className="flex-1" />
            <Link href={facetHref(g.facet.mediaType, g.facet.field, g.facet.value, t.has(`facet.${g.facet.field}`) ? t(`facet.${g.facet.field}`) : undefined)} className="shrink-0 text-more text-accent-text hover:underline">
              {t("all")}
            </Link>
          </header>
          <div className="flex flex-col gap-1">
            {g.items.slice(0, 6).map((c) => (
              <Link key={`${c.mediaType}-${c.mediaId}`} href={workHref(c.mediaType, c.mediaId)} className="rel-item group">
                <span className={cn("rel-cv", coverAspect(c.mediaType) < 1 && "tall")}>
                  <DeskCover url={c.coverUrl} aspect={coverAspect(c.mediaType)} alt={c.title} />
                </span>
                <span className="flex min-w-0 flex-col gap-1 pt-0.5">
                  <span className="line-clamp-2 text-caption text-ink group-hover:text-accent-text">{c.title}</span>
                  <span className="truncate text-card-sub text-faint">{[cardSubtitle(c, b), c.rating ? `★ ${c.rating.toFixed(1)}` : null].filter(Boolean).join(" · ")}</span>
                </span>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </>
  );
}
