"use client";

/**
 * 相关推荐 —— 后端按类型给出分组 (同一季度 / 同一工作室 / 同题材 …), 客户端照单渲染。
 *
 * ⭐ 分组本身、分组顺序、每组放哪些作品【全部由后端决定】, 前端不筛不排。
 * ⭐ 分组标题按 key 翻译 (方案决策 ④): 后端给的 label 是中文, 日文界面要自己翻。
 *   ⚠️ 翻译表里没有的新 key 退回显示后端的 label —— 后端先加了一种分组, 前端没跟上时,
 *   显示中文总比显示一串 "related.sameXxx" 好。
 * ⚠️ 推荐单独一次请求 (契约: 首屏不必等推荐算完), 失败时整块不出现 —— 它是附加内容。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { MediaCardTile, Shelf, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";

export function RelatedGroups({ mediaType, load }: { mediaType: MediaType; load: () => Promise<RelatedResponse> }) {
  const t = useTranslations("work.related");
  const { state } = useSection(load);
  if (state.status !== "loaded") return null;
  const groups = (state.data?.groups ?? []).filter((g) => g.items.length > 0);
  if (groups.length === 0) return null;

  return (
    <div className="flex flex-col gap-8">
      {groups.map((g) => (
        <section key={g.key} className="flex flex-col gap-3">
          <h2 className="flex items-baseline gap-2">
            <span className="font-serif text-section font-extrabold text-ink">{t.has(g.key) ? t(g.key) : g.label}</span>
            {g.value && <span className="truncate text-caption text-muted">{g.value}</span>}
          </h2>
          <Shelf
            items={g.items}
            mediaType={mediaType}
            itemKey={(c) => `${c.mediaType}-${c.mediaId}`}
            renderItem={(c) => (
              <Link href={workHref(c.mediaType, c.mediaId)} className="group block">
                <MediaCardTile card={c} />
              </Link>
            )}
          />
        </section>
      ))}
    </div>
  );
}
