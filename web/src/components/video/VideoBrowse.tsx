"use client";

/**
 * 单类完整网格 (/video?type=anime&tag=12) —— 从首页某一段的"查看全部 ›"进来。
 *
 *     动漫 剧集 电影  │  奇幻 战斗 恋爱 …          ← 吸顶
 *     [  ][  ][  ][  ][  ][  ][  ][  ]            ← 滚到底自动加载
 *
 * ⭐ 筛选状态在网址里: 可分享、可收藏、后退回到上一个筛选。
 * ⭐ 数据: 不带标签 → /browse/{type}/recent; 带标签 → /browse/by-facet?field=tag。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回视频首页, ⛔ 不猜一个默认类型。
 */
import { Suspense, useCallback, useEffect } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { browseByFacet, listMediaTags, listRecentByType } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { ScopeChip, useMediaTypeLabel, useSection, type LoadPage } from "@/components/desk";
import { VIDEO_TYPES } from "@/components/shell/routes";
import { PosterGrid } from "./PosterGrid";

const PAGE_SIZE = 40;

export function VideoBrowse() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <BrowseContent />
    </Suspense>
  );
}

function BrowseContent() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const type = VIDEO_TYPES.find((t) => t === params.get("type")) ?? null;
  const tag = parseTag(params.get("tag"));

  useEffect(() => {
    if (type === null) router.replace("/");
  }, [type, router]);

  const onChange = useCallback(
    (nextType: MediaType, nextTag: number | null) => {
      const q = new URLSearchParams({ type: nextType });
      if (nextTag !== null) q.set("tag", String(nextTag));
      // ⭐ push 而不是 replace: 每次筛选是一个历史条目, 后退能回到上一个筛选
      router.push(`${pathname}?${q}`, { scroll: false });
    },
    [router, pathname],
  );

  if (type === null) return null;
  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-6 px-4 py-5 min-[900px]:px-8">
      <div className="sticky top-14 z-10 -mx-4 bg-surface/95 px-4 py-2 backdrop-blur min-[900px]:-mx-8 min-[900px]:px-8">
        <TypeFilter type={type} tag={tag} onChange={onChange} />
      </div>
      {/* ⭐ key 随筛选条件变: 条件一变整张网格重建, 游标与已加载的卡片一并清空 */}
      <PosterGrid key={`${type}-${tag ?? ""}`} loadPage={loaderFor(type, tag)} />
    </div>
  );
}

/**
 * 类型 │ 标签, 一排。
 * ⭐ 竖线左边回答"是什么", 右边回答"讲什么" (与 iOS 音声那一排同一个设计)。
 * ⚠️ 名字为空的标签跳过 —— 契约: 取不到名字时服务端仍给出这一项, 由客户端决定不画。
 */
function TypeFilter({
  type,
  tag,
  onChange,
}: {
  type: MediaType;
  tag: number | null;
  onChange: (type: MediaType, tag: number | null) => void;
}) {
  const typeLabel = useMediaTypeLabel();
  return (
    <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
      {VIDEO_TYPES.map((mt) => (
        <ScopeChip key={mt} selected={type === mt && tag === null} onClick={() => onChange(mt, null)}>
          {typeLabel(mt)}
        </ScopeChip>
      ))}
      {/* ⚠️ key=type: 换类型时整个标签段重建, 旧类型的标签不会闪一下 */}
      <TagChips key={type} type={type} tag={tag} onChange={onChange} />
    </div>
  );
}

function TagChips({
  type,
  tag,
  onChange,
}: {
  type: MediaType;
  tag: number | null;
  onChange: (type: MediaType, tag: number | null) => void;
}) {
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

function loaderFor(type: MediaType, tag: number | null): LoadPage {
  if (tag === null) return (cursor) => listRecentByType(type, { limit: PAGE_SIZE, cursor });
  return (cursor) => browseByFacet({ mediaType: type, field: "tag", value: String(tag), limit: PAGE_SIZE, cursor });
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}
