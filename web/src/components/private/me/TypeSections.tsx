"use client";

/**
 * 「我的私密」的收藏 / 在追: 类型筛选 + 按类型分段的墙。
 *   不筛选: 每一类一段 (各取一页, 卡的样子按这一类; 那一类还有更多时段头给「全部 ›」去只看这一类)
 *   只看一类: 那一类的整墙, 滚动加载
 * ⭐ 分类型取数在后端 (mediaType 参数), ⛔ 前端不拿混排的列表自己分组。
 * ⭐ 数量都是后端给的 total: 头部 = 整个私密领域的总数 (一次 limit=1 的请求), 段头 = 那一类的总数。⛔ 前端不累加各段 / 各页的张数。
 * ⭐ 音声没有封面: 用行列表 (与音声分类页同一个 RowList, 哪一类用行列表看领域配置的 homeAs), ⛔ 不画一排空白海报;
 *   头部底图也只从有图的卡里取。
 */
import Link from "next/link";
import { Suspense, useEffect, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { ShapedCard } from "@/components/browse/ShapedCard";
import { InfiniteRows, RowList } from "@/components/browse/VoiceRows";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { MeTypeChips } from "@/components/me/MeTypeChips";
import { useTypeFilter } from "@/components/me/useTypeFilter";
import type { TypeRule } from "@/components/shell/typeRules";
import { useMeHero, type MeHeroInfo } from "@/components/me/meHero";
import { useCardMarks } from "@/components/me/useCardMarks";
import { workHref } from "@/components/shell/routes";
import { PosterGrid } from "@/components/video/PosterGrid";
import g from "@/components/video/PosterGrid.module.css";
import { cn } from "@/components/desk/cn";

type Load = (p: { domain: "private"; mediaType?: MediaType; limit: number; cursor?: string }) => Promise<MediaCardPage>;

const SECTION = 24;

interface TypeSectionsProps {
  /** 按哪一条规则给类型筛选与分段 */
  rule: TypeRule;
  load: Load;
  emptyText: string;
  /** 墙上方另放的东西 (在追: 「更新了」) */
  top?: ReactNode;
  hero?: Pick<MeHeroInfo, "sub" | "feature">;
}

export function TypeSections(props: TypeSectionsProps) {
  return (
    <Suspense>
      <Content {...props} />
    </Suspense>
  );
}

function Content({ rule, load, emptyText, top, hero }: TypeSectionsProps) {
  const t = useTranslations("me");
  const { types, type } = useTypeFilter(rule, "private");
  // 没取到能筛哪几类: 照私密区的全部类型分段 (没有内容的那一段本来就不画)
  const sections = types === null ? privateDomain.types.map((x) => x.mediaType) : (types ?? []);
  const [done, setDone] = useState<Record<string, number>>({});
  const [lead, setLead] = useState<MediaCard | null>(null);
  // 头部的数: 整个领域的总数 (后端数的), 只为它取一张
  const all = useSection(() => load({ domain: "private", limit: 1 }));
  const total = all.state.status === "loaded" ? all.state.data?.total : undefined;
  const firstType = sections.find((mt) => (done[mt] ?? 0) > 0);
  useMeHero({ count: type === null && total !== undefined ? t("nTitles", { n: total }) : undefined, sub: hero?.sub, feature: hero?.feature ?? lead });
  return (
    <>
      {top}
      <div style={{ marginTop: top ? 48 : 30 }}>
        <MeTypeChips types={types} current={type} />
      </div>
      {type === undefined ? null : type !== null ? (
        sourceOf(privateDomain, type)?.homeAs === "rows" ? (
          <InfiniteRows key={type} two loadPage={(cursor) => load({ domain: "private", mediaType: type, limit: 40, cursor })} />
        ) : (
          <PosterGrid key={type} skeletonType={type} shape={sourceOf(privateDomain, type)?.card} emptyText={emptyText} loadPage={(cursor) => load({ domain: "private", mediaType: type, limit: 40, cursor })} />
        )
      ) : (
        sections.map((mt) => <Section
            key={mt}
            mediaType={mt}
            load={load}
            onDone={(n, c) => {
              setDone((d) => (d[mt] === n ? d : { ...d, [mt]: n }));
              // 头部底图只取有图的卡 (音声没有封面)
              if (c && (c.coverUrl || c.backdropUrl)) setLead((x) => x ?? c);
            }}
            first={mt === firstType}
          />)
      )}
      {type === null && total === 0 && <p className={g.note}>{emptyText}</p>}
    </>
  );
}

/** 一类一段: 一页的卡; onDone 报这一段有没有卡 (决定哪一段是第一段) 与第一张 (头部配图) */
function Section({ mediaType, load, onDone, first }: { mediaType: MediaType; load: Load; onDone: (n: number, first?: MediaCard) => void; first: boolean }) {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const src = sourceOf(privateDomain, mediaType);
  const shape = src?.card ?? "poster";
  const { state, reload } = useSection(() => load({ domain: "private", mediaType, limit: SECTION }));
  const cards = state.status === "loaded" ? (state.data?.items ?? []) : [];
  const more = state.status === "loaded" && !!state.data?.nextCursor;
  const mark = useCardMarks(cards);
  const total = state.status === "loaded" ? state.data?.total : undefined;
  useEffect(() => {
    if (state.status === "loaded") onDone(cards.length, cards[0]);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在这一段取完时报一次 (onDone 每次渲染都是新的)
  }, [state.status, cards.length]);
  if (state.status === "loading" || (state.status === "loaded" && cards.length === 0)) return null;
  return (
    <ShelfRow
      first={first}
      title={typeLabel(mediaType)}
      sub={total !== undefined ? t("nTitles", { n: total }) : undefined}
      more={more ? { label: t("filterAll"), href: `${pathname}?${new URLSearchParams({ type: mediaType })}` } : undefined}
      noArrows
    >
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : src?.homeAs === "rows" ? (
        <RowList items={cards} two />
      ) : (
        <ul className={cn(g.grid, shape === "jacket" ? g.jacket : g.land)}>
          {cards.map((c) => (
            <li key={c.mediaId} className={g.item}>
              <Link href={workHref(c.mediaType, c.mediaId)}>
                <ShapedCard shape={shape} card={c} badge={mark(c)} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </ShelfRow>
  );
}
