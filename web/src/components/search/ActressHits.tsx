"use client";

/**
 * 私密搜索最上面的一组「主演」: 名字包含关键词的 AV 主演 + 部数 (后端给: SearchResult.actresses, 只在私密域的第一页出现)。
 * ⭐ 点一个去主演页 (契约: by-facet mediaType=av&field=actress)。没有命中就不出现。
 */
import { useTranslations } from "next-intl";
import type { ActressCount } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip } from "@/components/desk";
import { facetHref } from "@/components/shell/routes";

export function ActressHits({ items, onPick, className, headClass }: { items?: ActressCount[]; onPick?: () => void; className?: string; headClass?: string }) {
  const t = useTranslations("search");
  if (!items?.length) return null;
  return (
    <section className={className}>
      <div className={headClass}>
        {t("actresses")}
        <span>{items.length}</span>
      </div>
      <ChipRow label={t("actresses")}>
        {items.map((a) => (
          <span key={a.name} onClick={onPick}>
            <ScopeChip href={facetHref("av", "actress", a.name)} count={a.count}>
              {a.name}
            </ScopeChip>
          </span>
        ))}
      </ChipRow>
    </section>
  );
}
