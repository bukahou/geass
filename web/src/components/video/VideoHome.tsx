"use client";

/**
 * 视频首页 (/) —— 一进来就是满屏作品, 按类型分好段。
 *
 *     继续看  [▓▓][▓▓][▓▓]                         ← 有记录才出现
 *     动漫  95                          查看全部 ›
 *     [  ][  ][  ][  ][  ][  ][  ][  ]             ← 每段恰好两行, 列数随屏宽
 *     [  ][  ][  ][  ][  ][  ][  ][  ]
 *     电影  60                          查看全部 ›
 *     …
 *
 * # ⭐ 为什么分段而不是混排 (2026-09-30 用户裁定)
 * 上一版"全部"是三类按入库时间混排, 用户反馈"有点乱": 数据多为批量导入, 同批次的
 * 动漫和电影交错出现, 卡片上又没有类型标记。按类型分段是最容易理解的结构,
 * "查看全部 ›"进入该类的完整网格 (/video?type=), 两个层级自然衔接。
 *
 * # 数据
 *   计数   → /browse/library (一次)
 *   每一段 → /browse/{type}/recent (各一次, 各自成败)
 * ⭐ 前端不合并、不排序; 每段独立取数, 一段失败只影响那一段。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { getLibraryOverview, listRecentByType } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { SectionEmpty, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { VIDEO_TYPES } from "@/components/shell/routes";
import { ContinueRow } from "./ContinueRow";
import { TwoRowGrid } from "./TwoRowGrid";

/** 每段取多少张: 够最宽屏的两行 (1600px 容器约 9 列 × 2) 再留点余量 */
const SECTION_FETCH = 24;

export function VideoHome() {
  const counts = useSection(async () => {
    const overview = await getLibraryOverview();
    return new Map((overview?.sections ?? []).map((s) => [s.mediaType, s.count]));
  });
  const countOf = (mt: MediaType) => (counts.state.status === "loaded" ? counts.state.data.get(mt) : undefined);

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
      <ContinueRow />
      {VIDEO_TYPES.map((mt) => (
        <TypeSection key={mt} mediaType={mt} count={countOf(mt)} />
      ))}
    </div>
  );
}

function TypeSection({ mediaType, count }: { mediaType: MediaType; count?: number }) {
  const t = useTranslations("video");
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(async () => (await listRecentByType(mediaType, { limit: SECTION_FETCH }))?.items ?? []);

  return (
    <section className="flex flex-col gap-4">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{typeLabel(mediaType)}</h2>
        {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
        <span className="flex-1" />
        <Link href={`/video?type=${mediaType}`} className="text-more text-accent-text hover:underline">
          {t("viewAll")}
        </Link>
      </header>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : state.status === "loaded" && state.data.length === 0 ? (
        <SectionEmpty>{t("grid.empty")}</SectionEmpty>
      ) : (
        <TwoRowGrid items={state.status === "loaded" ? state.data : null} />
      )}
    </section>
  );
}
