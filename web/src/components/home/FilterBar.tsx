"use client";

/**
 * 首页那一排筛选: [全部] 动漫 剧集 电影 │ 标签…
 *
 * ⭐ 竖线左边回答"是什么", 右边回答"讲什么" (与 iOS 音声那一排同一个设计)。
 * ⭐ 标签只在选定了【某一类】时出现: 标签是按类型统计的 (/browse/{type}/tags),
 *   "全部"下没有一份跨类型的标签清单, ⛔ 前端也不去拼三份再合并 —— 那是后端的活。
 * ⚠️ 名字为空的标签跳过 —— 契约写明: 取不到名字时服务端仍给出这一项 (免得"前 10 段"静默变 9 段),
 *   由客户端决定不画。
 */
import { useTranslations } from "next-intl";
import { listMediaTags } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { ScopeChip, useMediaTypeLabel } from "@/components/desk";
import { useSection } from "./useSection";

export const HOME_TYPES: MediaType[] = ["anime", "drama", "movie"];

interface FilterBarProps {
  type: MediaType | null;
  tag: number | null;
  onChange: (type: MediaType | null, tag: number | null) => void;
}

export function FilterBar({ type, tag, onChange }: FilterBarProps) {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();

  return (
    <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
      <ScopeChip selected={type === null} onClick={() => onChange(null, null)}>
        {t("filter.all")}
      </ScopeChip>
      {HOME_TYPES.map((mt) => (
        <ScopeChip key={mt} selected={type === mt && tag === null} onClick={() => onChange(mt, null)}>
          {typeLabel(mt)}
        </ScopeChip>
      ))}
      {/* ⚠️ key=type: 换类型时整个标签段重建, 旧类型的标签不会闪一下 */}
      {type && <TagChips key={type} type={type} tag={tag} onChange={onChange} />}
    </div>
  );
}

function TagChips({ type, tag, onChange }: { type: MediaType; tag: number | null; onChange: FilterBarProps["onChange"] }) {
  const { state } = useSection(async () => (await listMediaTags(type, { limit: 20 }))?.items ?? []);
  if (state.status !== "loaded" || state.data.length === 0) return null;
  return (
    <>
      <span aria-hidden className="mx-1 h-5 w-px shrink-0 bg-line" />
      {state.data
        .filter((tc) => tc.name)
        .map((tc) => (
          <ScopeChip
            key={tc.id}
            selected={tag === tc.id}
            // 再点一次已选中的标签 = 取消, 回到这一类的全部
            onClick={() => onChange(type, tag === tc.id ? null : tc.id)}
            count={tc.count}
          >
            {tc.name}
          </ScopeChip>
        ))}
    </>
  );
}
