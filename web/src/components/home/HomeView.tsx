"use client";

/**
 * 首页 —— 回答「这里有什么」: 一进来就是满屏作品。
 *
 *     继续看  [▓▓][▓▓][▓▓]                     ← 有记录才出现
 *     [全部] 动漫 剧集 电影  │  奇幻 战斗 …     ← 筛选, 吸顶
 *     [  ][  ][  ][  ][  ][  ][  ][  ]         ← 海报网格, 滚到底自动加载
 *     [  ][  ][  ][  ][  ][  ][  ][  ]
 *
 * # ⭐ 为什么不照搬 iOS 首页 (2026-09-30 用户裁定)
 * iOS 首页答的是"接下来看什么": 手机屏小, 只放得下几件"要做的事" (正在看 / 今天一张)。
 * 用户看过照搬版后指出:「现在的首页设计还是移动端的思想。主页需要进去就可以看到内容,
 * 而不是固定的设计内容。」⇒ 网页首页答"这里有什么", 首页本身就是片库。
 * ⛔ "今天一张"不在网页上: 它是为"小屏只放一件事"设计的, 满屏内容时意义很弱。
 *
 * # 筛选状态放在网址里 (?type=anime&tag=12)
 * 可以分享、可以收藏、浏览器后退能回到上一个筛选 —— 这是网页相对 App 的优势。
 *
 * # 数据源 (全部由后端排好序, 前端不合并、不排序)
 *   全部       → /browse/recent?types=anime,drama,movie   (后端跨类归并)
 *   某一类     → /browse/{type}/recent
 *   某类某标签 → /browse/by-facet?field=tag
 */
import { Suspense, useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { browseByFacet, listRecentByType, listRecentMixed } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { ContinueRow } from "./ContinueRow";
import { FilterBar, HOME_TYPES } from "./FilterBar";
import { PosterGrid } from "./PosterGrid";
import type { LoadPage } from "./useInfiniteCards";

const PAGE_SIZE = 40;

export function HomeView() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <HomeContent />
    </Suspense>
  );
}

function HomeContent() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const type = parseType(params.get("type"));
  const tag = type ? parseTag(params.get("tag")) : null;

  const onChange = useCallback(
    (nextType: MediaType | null, nextTag: number | null) => {
      const q = new URLSearchParams();
      if (nextType) q.set("type", nextType);
      if (nextType && nextTag !== null) q.set("tag", String(nextTag));
      const qs = q.toString();
      // ⭐ push 而不是 replace: 每次筛选是一个历史条目, 后退能回到上一个筛选
      router.push(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [router, pathname],
  );

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-6 px-4 py-5 min-[900px]:px-8">
      <ContinueRow />
      <div className="sticky top-0 z-10 -mx-4 bg-surface/95 px-4 py-2 backdrop-blur min-[600px]:top-14 min-[900px]:-mx-8 min-[900px]:px-8">
        <FilterBar type={type} tag={tag} onChange={onChange} />
      </div>
      {/* ⭐ key 随筛选条件变: 条件一变整张网格重建, 游标与已加载的卡片一并清空 */}
      <PosterGrid key={`${type ?? "all"}-${tag ?? ""}`} loadPage={loaderFor(type, tag)} />
    </div>
  );
}

function loaderFor(type: MediaType | null, tag: number | null): LoadPage {
  if (type === null) return (cursor) => listRecentMixed({ types: HOME_TYPES, limit: PAGE_SIZE, cursor });
  if (tag === null) return (cursor) => listRecentByType(type, { limit: PAGE_SIZE, cursor });
  return (cursor) => browseByFacet({ mediaType: type, field: "tag", value: String(tag), limit: PAGE_SIZE, cursor });
}

/** 网址里的 type 只认首页那三类; 其余 (手改的、过时的) 一律当"全部" */
function parseType(raw: string | null): MediaType | null {
  return HOME_TYPES.find((t) => t === raw) ?? null;
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}
