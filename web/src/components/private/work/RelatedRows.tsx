"use client";

/**
 * 私密作品页底部的「相关作品」—— 后端给的分组 (同一主演 / 同一厂牌 / 同题材 …) 各一排, 带左右翻页。
 * ⭐ 分组本身、顺序、每组放哪些作品【全部由后端决定】, 前端不筛不排; 有同系列 volumes 时后端已不出「同一系列」那组。
 * ⭐ 组名按 key 翻译 (后端的 label 是中文; 某一类叫法不同的在 relatedOf.<类型> 里); 「全部」去维度页 (题材组合的值是 id 串, 另带题材名作页面标题)。
 * ⚠️ 单独一次请求; 加载中不占位 (它在页底), 失败只在这一块说、只重试这一块。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { RelatedResponse } from "@/api/v2/generated/model";
import { SectionFailure, Shelf, ShelfRow, type SectionState } from "@/components/desk";
import type { TypeSource } from "@/components/browse/domain";
import { ShapedCard, railColsOf } from "@/components/browse/ShapedCard";
import { useCardMarks } from "@/components/me/useCardMarks";
import { facetHref, workHref } from "@/components/shell/routes";
import s from "./Work.module.css";

export function RelatedRows({ id, src, state, onRetry }: { id: string; src: TypeSource; state: SectionState<RelatedResponse>; onRetry: () => void }) {
  const t = useTranslations("work");
  if (state.status === "loading") return null;
  const groups = state.status === "loaded" ? state.data.groups.filter((g) => g.items.length > 0) : [];
  if (state.status === "loaded" && !groups.length) return null;
  return (
    <section id={id} className={s.rels}>
      <div className={s.relsH}>
        <h2>{t("nav.related")}</h2>
      </div>
      {state.status === "failed" ? <SectionFailure onRetry={onRetry} /> : groups.map((g) => <Group key={g.key} src={src} group={g} />)}
    </section>
  );
}

function Group({ src, group: g }: { src: TypeSource; group: RelatedResponse["groups"][number] }) {
  const t = useTranslations("work");
  const mark = useCardMarks(g.items);
  const shape = src.card ?? "poster";
  return (
    <ShelfRow
      className={s.rel}
      title={t.has(`relatedOf.${src.mediaType}.${g.key}`) ? t(`relatedOf.${src.mediaType}.${g.key}`) : t.has(`related.${g.key}`) ? t(`related.${g.key}`) : g.label}
      sub={g.value}
      more={{ label: t("all"), href: facetHref(g.facet.mediaType, g.facet.field, g.facet.value, undefined, g.facet.field === "tag" ? g.value : undefined) }}
    >
      <Shelf
        items={g.items}
        cols={railColsOf(shape)}
        itemKey={(c) => `${c.mediaType}-${c.mediaId}`}
        label={g.label}
        renderItem={(c) => (
          <Link href={workHref(c.mediaType, c.mediaId)}>
            <ShapedCard shape={shape} card={c} badge={mark(c)} />
          </Link>
        )}
      />
    </ShelfRow>
  );
}
