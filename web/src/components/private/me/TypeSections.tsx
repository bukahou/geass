"use client";

/**
 * 「我的私密」的收藏 / 在追: 类型筛选 + 按类型分段的墙。
 *   不筛选: 每一类一段 (各取一页, 卡的样子按这一类; 那一类还有更多时段头给「全部 ›」去只看这一类)
 *   只看一类: 那一类的整墙, 滚动加载
 * ⭐ 分类型取数在后端 (mediaType 参数), ⛔ 前端不拿混排的列表自己分组。
 * ⭐ 头部数量: 不筛选且每一段都一页取完时才报 (各段张数之和); 有没取完的段就不报, ⛔ 不报一个不准的数。
 */
import Link from "next/link";
import { Suspense, useEffect, useState, type ReactNode } from "react";
import { useSearchParams, usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { ShapedCard } from "@/components/browse/ShapedCard";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { MeTypeChips, useMeTypes } from "@/components/me/MeTypeChips";
import type { MeTypeSet } from "@/components/me/meTypes";
import { useMeHero, type MeHeroInfo } from "@/components/me/meHero";
import { useCardMarks } from "@/components/me/useCardMarks";
import { workHref } from "@/components/shell/routes";
import { PosterGrid } from "@/components/video/PosterGrid";
import g from "@/components/video/PosterGrid.module.css";
import { cn } from "@/components/desk/cn";

type Load = (p: { domain: "private"; mediaType?: MediaType; limit: number; cursor?: string }) => Promise<MediaCardPage>;

const SECTION = 24;

interface TypeSectionsProps {
  types: MeTypeSet;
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

function Content({ types, load, emptyText, top, hero }: TypeSectionsProps) {
  const t = useTranslations("me");
  const allowed = useMeTypes(types, "private");
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  const [done, setDone] = useState<Record<string, number | null>>({});
  const [lead, setLead] = useState<MediaCard | null>(null);
  const counted = allowed.every((mt) => done[mt] !== undefined && done[mt] !== null);
  const total = counted ? allowed.reduce((n, mt) => n + (done[mt] ?? 0), 0) : undefined;
  const firstType = allowed.find((mt) => (done[mt] ?? 0) > 0);
  useMeHero({ count: type === null && total !== undefined ? t("nTitles", { n: total }) : undefined, sub: hero?.sub, feature: hero?.feature ?? lead });
  return (
    <>
      {top}
      <div style={{ marginTop: top ? 48 : 30 }}>
        <MeTypeChips types={allowed} current={type} />
      </div>
      {type !== null ? (
        <PosterGrid key={type} skeletonType={type} shape={sourceOf(privateDomain, type)?.card} emptyText={emptyText} loadPage={(cursor) => load({ domain: "private", mediaType: type, limit: 40, cursor })} />
      ) : (
        allowed.map((mt) => <Section
            key={mt}
            mediaType={mt}
            load={load}
            onDone={(n, c) => {
              setDone((d) => (d[mt] === n ? d : { ...d, [mt]: n }));
              if (c) setLead((x) => x ?? c);
            }}
            first={mt === firstType}
          />)
      )}
      {type === null && counted && total === 0 && <p className={g.note}>{emptyText}</p>}
    </>
  );
}

/** 一类一段: 一页的卡; onDone 报这一段的张数 (还有下一页时报 null = 不准) */
function Section({ mediaType, load, onDone, first }: { mediaType: MediaType; load: Load; onDone: (n: number | null, first?: MediaCard) => void; first: boolean }) {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const shape = sourceOf(privateDomain, mediaType)?.card ?? "poster";
  const { state, reload } = useSection(() => load({ domain: "private", mediaType, limit: SECTION }));
  const cards = state.status === "loaded" ? (state.data?.items ?? []) : [];
  const more = state.status === "loaded" && !!state.data?.nextCursor;
  const mark = useCardMarks(cards);
  useEffect(() => {
    if (state.status === "loaded") onDone(more ? null : cards.length, cards[0]);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在这一段取完时报一次 (onDone 每次渲染都是新的)
  }, [state.status, more, cards.length]);
  if (state.status === "loading" || (state.status === "loaded" && cards.length === 0)) return null;
  return (
    <ShelfRow
      first={first}
      title={typeLabel(mediaType)}
      sub={more ? undefined : t("nTitles", { n: cards.length })}
      more={more ? { label: t("filterAll"), href: `${pathname}?${new URLSearchParams({ type: mediaType })}` } : undefined}
      noArrows
    >
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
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
