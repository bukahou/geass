"use client";

/**
 * 相关推荐 —— 后端按类型给出分组 (同一季度 / 同一工作室 / 同题材 …), 每组一条货架, 「全部」进维度结果页。
 *
 * ⭐ 分组本身、分组顺序、每组放哪些作品【全部由后端决定】, 前端不筛不排。
 * ⭐ 分组标题按 key 翻译: 后端给的 label 是中文, 日文界面要自己翻。
 *   ⚠️ 翻译表里没有的新 key 退回显示后端的 label —— 后端先加了一种分组、前端没跟上时不至于显示一串键名。
 * ⚠️ 单独一次请求 (首屏不必等推荐算完), 失败时整块不出现 —— 它是附加内容。
 */
import { useTranslations } from "next-intl";
import type { RelatedResponse } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useSection } from "@/components/desk";
import { facetHref } from "@/components/shell/routes";
import { CardRail } from "@/components/video/CardRail";

export function RelatedRows({ load }: { load: () => Promise<RelatedResponse> }) {
  const t = useTranslations("work");
  const { state, reload } = useSection(load);
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (state.status !== "loaded") return null;
  const groups = (state.data?.groups ?? []).filter((g) => g.items.length > 0);
  return (
    <>
      {groups.map((g) => (
        <ShelfRow
          key={g.key}
          title={t.has(`related.${g.key}`) ? t(`related.${g.key}`) : g.label}
          sub={g.value}
          more={{ label: t("all"), href: facetHref(g.facet.mediaType, g.facet.field, g.facet.value, t.has(`facet.${g.facet.field}`) ? t(`facet.${g.facet.field}`) : undefined) }}
        >
          <CardRail cards={g.items} />
        </ShelfRow>
      ))}
    </>
  );
}
