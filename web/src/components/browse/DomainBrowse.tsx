"use client";

/**
 * 单类完整网格 —— 视频 (/video?type=) 与私密 (/private?type=) 共用。
 *
 *     AV 里番 3D 短剧 音声                         ← 类型
 *     [全部] 音声 喊麦  │  人妻 32  中出 32 …        ← 子筛选 (仅音声) │ 标签; 同一排、互斥单选
 *     [  ][  ][  ][  ][  ][  ][  ][  ]            ← 滚到底自动加载
 *
 * ⭐ 竖线左边回答"是什么", 右边回答"讲什么" (iOS 音声那一排同一个设计)。
 * ⭐ 标签清单随子筛选变 (后端只统计那一档作品身上的标签); 某一档没有标签时,
 *   右半边连同竖线整段不渲染 —— 零特判, ⛔ 不写 if (hanmai) 之类的判断 (有没有标签是数据, 会变)。
 * ⭐ 筛选状态在网址里 (?type=&sub=&tag=): 可分享、可收藏、后退回到上一个筛选。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回领域首页, ⛔ 不猜一个默认类型。
 */
import { useCallback, useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { ScopeChip, useMediaTypeLabel, useSection, type LoadPage } from "@/components/desk";
import { PosterGrid } from "@/components/video/PosterGrid";
import { sourceOf, type Domain, type TypeSource } from "./domain";

const PAGE_SIZE = 40;

export function DomainBrowse({ domain }: { domain: Domain }) {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(domain, params.get("type"));
  // 子筛选只认这一类配置里有的值; 其余 (手改的) 当作"全部"
  const sub = src?.subFilters?.find((f) => f.value === params.get("sub"))?.value ?? null;
  const tag = parseTag(params.get("tag"));

  useEffect(() => {
    if (!src) router.replace(domain.homeHref);
  }, [src, router, domain.homeHref]);

  const go = useCallback(
    (type: MediaType, next: { tag?: number | null; sub?: string | null }) =>
      // ⭐ push 而不是 replace: 每次筛选是一个历史条目, 后退能回到上一个筛选
      router.push(domain.browseHref(type, next), { scroll: false }),
    [router, domain],
  );

  if (!src) return null;
  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-6 px-4 py-5 min-[900px]:px-8">
      <div className="sticky top-14 z-10 -mx-4 flex flex-col gap-2 bg-surface/95 px-4 py-2 backdrop-blur min-[900px]:-mx-8 min-[900px]:px-8">
        <TypeChips domain={domain} current={src.mediaType} onPick={(t) => go(t, {})} />
        <FilterRow key={`${src.mediaType}-${sub ?? ""}`} src={src} sub={sub} tag={tag} go={go} />
      </div>
      {/* ⭐ key 随筛选条件变: 条件一变整张网格重建, 游标与已加载的卡片一并清空 */}
      <PosterGrid key={`${src.mediaType}-${sub ?? ""}-${tag ?? ""}`} skeletonType={src.mediaType} loadPage={loaderFor(src, sub, tag)} />
    </div>
  );
}

function TypeChips({ domain, current, onPick }: { domain: Domain; current: MediaType; onPick: (t: MediaType) => void }) {
  const typeLabel = useMediaTypeLabel();
  // 只有一类的领域不需要类型这一排
  if (domain.types.length < 2) return null;
  return (
    <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
      {domain.types.map((s) => (
        <ScopeChip key={s.mediaType} selected={s.mediaType === current} onClick={() => onPick(s.mediaType)}>
          {typeLabel(s.mediaType)}
        </ScopeChip>
      ))}
    </div>
  );
}

/** 子筛选 │ 标签 —— 同一排、互斥单选 */
function FilterRow({
  src,
  sub,
  tag,
  go,
}: {
  src: TypeSource;
  sub: string | null;
  tag: number | null;
  go: (type: MediaType, next: { tag?: number | null; sub?: string | null }) => void;
}) {
  const t = useTranslations("browse.sub");
  // ⚠️ 标签清单随子筛选变 (后端只统计那一档作品身上的标签) —— 父组件用 key 让它在切子筛选时重建
  const { state } = useSection(() => src.tags({ limit: 20, sub: sub ?? undefined }));
  const tags = state.status === "loaded" ? state.data.filter((tc) => tc.name) : [];
  const hasSubs = !!src.subFilters?.length;
  if (!hasSubs && tags.length === 0) return null;

  return (
    <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
      {hasSubs && (
        <>
          <ScopeChip selected={sub === null && tag === null} onClick={() => go(src.mediaType, {})}>
            {t("all")}
          </ScopeChip>
          {src.subFilters!.map((f) => (
            <ScopeChip key={f.value} selected={sub === f.value && tag === null} onClick={() => go(src.mediaType, { sub: f.value })}>
              {t(f.labelKey)}
            </ScopeChip>
          ))}
        </>
      )}
      {/* 这一档没有标签时 ⇒ 竖线与右半边整段不渲染 */}
      {tags.length > 0 && (
        <>
          {hasSubs && <span aria-hidden className="mx-1 h-5 w-px shrink-0 bg-line" />}
          {tags.map((tc) => (
            <ScopeChip
              key={tc.id}
              selected={tag === tc.id}
              // 再点一次已选中的标签 = 取消; 选标签时保留当前子筛选, 后退能回来
              onClick={() => go(src.mediaType, { sub, tag: tag === tc.id ? null : tc.id })}
              count={tc.count}
            >
              {tc.name}
            </ScopeChip>
          ))}
        </>
      )}
    </div>
  );
}

function loaderFor(src: TypeSource, sub: string | null, tag: number | null): LoadPage {
  if (tag !== null) return (cursor) => src.byTag({ tagId: tag, limit: PAGE_SIZE, cursor });
  return (cursor) => src.latest({ limit: PAGE_SIZE, cursor, sub: sub ?? undefined });
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}
