"use client";

/**
 * 海报网格 —— 首页的主体, 一进来就是满屏作品。
 *
 * ⭐ 列数跟着屏宽自动排 (auto-fill), ⛔ 不写死几列: 同一张网格在手机上两三列、
 *   宽屏上八九列, 卡片本身的尺寸保持在舒服的区间。
 * ⭐ 滚到底前 800px 就开始取下一页 —— 等真滚到底才取, 用户会看到一截空白。
 */
import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { MediaCardTile, SectionEmpty, SectionFailure, coverAspect } from "@/components/desk";
import { useInfiniteCards, type LoadPage } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardSubtitle } from "./cardSubtitle";

const GRID = "grid grid-cols-[repeat(auto-fill,minmax(132px,1fr))] gap-x-4 gap-y-6 min-[900px]:grid-cols-[repeat(auto-fill,minmax(164px,1fr))]";

/**
 * @param skeletonType 加载骨架按哪一类的封面比例画 —— 与真实卡片同形, 内容到来时不跳版
 * @param badgeFor 卡片角标 (如在追的「新 3 集」); 不给则无
 * @param action 卡片上的操作 (如片单的「移出」); 拿到 hide() —— 操作成功后把这张卡从网格里拿掉, ⛔ 不整页重载
 */
export function PosterGrid({
  loadPage,
  skeletonType = "anime",
  badgeFor,
  action,
}: {
  loadPage: LoadPage;
  skeletonType?: MediaType;
  badgeFor?: (card: MediaCard) => string | undefined;
  action?: (card: MediaCard, hide: () => void) => ReactNode;
}) {
  const t = useTranslations("browse");
  const { items: loaded, status, fetchNext } = useInfiniteCards(loadPage);
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const keyOf = (c: MediaCard) => `${c.mediaType}-${c.mediaId}`;
  const items = hidden.size ? loaded.filter((c) => !hidden.has(keyOf(c))) : loaded;
  const sentinel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((entries) => entries[0]?.isIntersecting && fetchNext(), {
      rootMargin: "800px 0px",
    });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);

  if (status === "loading" && items.length === 0) return <GridSkeleton mediaType={skeletonType} />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty>{t("grid.empty")}</SectionEmpty>;

  return (
    <>
      <ul className={GRID}>
        {items.map((card) => (
          <li key={keyOf(card)} className="group/item relative">
            <Link href={workHref(card.mediaType, card.mediaId)} className="group block">
              <MediaCardTile card={card} subtitle={cardSubtitle(card, t)} badge={badgeFor?.(card)} />
            </Link>
            {action?.(card, () => setHidden((h) => new Set(h).add(keyOf(card))))}
          </li>
        ))}
      </ul>
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "loading" && <p className="py-6 text-center text-caption text-muted">{t("grid.loadingMore")}</p>}
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className="py-8 text-center text-caption text-faint">{t("grid.end")}</p>}
    </>
  );
}

/** 首屏骨架: 按真实网格的尺寸画, 内容到来时不跳版 */
function GridSkeleton({ mediaType }: { mediaType: MediaType }) {
  return (
    <ul className={GRID} aria-busy="true">
      {Array.from({ length: 18 }, (_, i) => (
        <li key={i}>
          <div className="skeleton rounded-cover" style={{ aspectRatio: coverAspect(mediaType) }} />
          <div className="skeleton mt-2 h-3.5 w-3/4 rounded" />
        </li>
      ))}
    </ul>
  );
}
