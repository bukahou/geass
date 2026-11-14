"use client";

/**
 * 海报网格 —— 首页的主体, 一进来就是满屏作品。
 *
 * ⭐ 列数跟着屏宽自动排 (auto-fill), ⛔ 不写死几列: 同一张网格在手机上两三列、
 *   宽屏上八九列, 卡片本身的尺寸保持在舒服的区间。
 * ⭐ 滚到底前 800px 就开始取下一页 —— 等真滚到底才取, 用户会看到一截空白。
 */
import Link from "next/link";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { MediaCardTile, SectionEmpty, SectionFailure, coverAspect } from "@/components/desk";
import { useInfiniteCards, type LoadPage } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { cardStat, cardSubtitleParts, type SubtitlePart } from "./cardSubtitle";

// 列宽按设计稿: 手机 100 (一行三张) / 宽屏 150
const GRID = "grid grid-cols-[repeat(auto-fill,minmax(100px,1fr))] gap-x-3 gap-y-5 min-[900px]:grid-cols-[repeat(auto-fill,minmax(150px,1fr))] min-[900px]:gap-x-4 min-[900px]:gap-y-6";
// 固定 4 列 (横版封套, 见 desk/mediaType.ts 的 gridColumns): 手机 2 张 / 宽屏 4 张。
// ⚠️ 类名必须写成完整字面量 —— Tailwind 只认源码里出现过的整串, 拼出来的不会生成样式。
const GRID_4 = "grid grid-cols-2 gap-x-3 gap-y-5 min-[900px]:grid-cols-4 min-[900px]:gap-x-4 min-[900px]:gap-y-6";

/**
 * @param skeletonType 加载骨架按哪一类的封面比例画 —— 与真实卡片同形, 内容到来时不跳版
 * @param badgeFor 卡片角标 (如在追的「新 3 集」); 不给则无
 * @param action 卡片上的操作 (如片单的「移出」); 拿到 hide() —— 操作成功后把这张卡从网格里拿掉, ⛔ 不整页重载
 * @param onTotal 全部翻完时报一次总张数 —— 给没有 total 字段的列表 (维度页) 显示数量; 没翻完不报, ⛔ 不报一个不准的数
 * @param subtitleFor 换一种副文案 (如「最新发布」把日期放第一段); 不给则用默认的 cardSubtitleParts
 * @param dividerBefore 在某张卡前插一行通栏分隔 (如「以下发布日期未知」); 返回 undefined 则不插
 * @param columns 固定列数 (目前只有 4: 横版封套); 不给则按最小列宽自动排
 */
export function PosterGrid({
  loadPage,
  skeletonType = "anime",
  badgeFor,
  action,
  onTotal,
  subtitleFor,
  dividerBefore,
  columns,
}: {
  loadPage: LoadPage;
  skeletonType?: MediaType;
  badgeFor?: (card: MediaCard) => string | undefined;
  action?: (card: MediaCard, hide: () => void) => ReactNode;
  onTotal?: (n: number) => void;
  subtitleFor?: (card: MediaCard) => SubtitlePart[];
  dividerBefore?: (prev: MediaCard | undefined, card: MediaCard) => string | undefined;
  columns?: 4;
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

  useEffect(() => {
    if (status === "done") onTotal?.(items.length);
  }, [status, items.length, onTotal]);

  if (status === "loading" && items.length === 0) return <GridSkeleton mediaType={skeletonType} columns={columns} />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty>{t("grid.empty")}</SectionEmpty>;

  return (
    <>
      <ul className={columns === 4 ? GRID_4 : GRID}>
        {items.map((card, i) => {
          const divider = dividerBefore?.(items[i - 1], card);
          return (
            <Fragment key={keyOf(card)}>
              {divider && (
                // ⭐ 通栏 (col-span-full): 网格列数随屏宽变, 分隔行始终独占一整行
                <li role="separator" className="col-span-full flex items-center gap-3 text-caption text-muted before:h-px before:flex-1 before:bg-line after:h-px after:flex-1 after:bg-line">
                  {divider}
                </li>
              )}
              <li className="group/item relative">
                <Link href={workHref(card.mediaType, card.mediaId)} className="group block">
                  <MediaCardTile
                    card={card}
                    subtitle={subtitleFor ? subtitleFor(card) : cardSubtitleParts(card, t)}
                    stat={cardStat(card, t)}
                    badge={badgeFor?.(card)}
                  />
                </Link>
                {action?.(card, () => setHidden((h) => new Set(h).add(keyOf(card))))}
              </li>
            </Fragment>
          );
        })}
      </ul>
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "loading" && <p className="py-6 text-center text-caption text-muted">{t("grid.loadingMore")}</p>}
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className="py-8 text-center text-caption text-faint">{t("grid.end")}</p>}
    </>
  );
}

/** 首屏骨架: 按真实网格的尺寸画, 内容到来时不跳版 */
function GridSkeleton({ mediaType, columns }: { mediaType: MediaType; columns?: 4 }) {
  return (
    <ul className={columns === 4 ? GRID_4 : GRID} aria-busy="true">
      {Array.from({ length: 18 }, (_, i) => (
        <li key={i}>
          <div className="skeleton rounded-cover" style={{ aspectRatio: coverAspect(mediaType) }} />
          <div className="skeleton mt-2 h-3.5 w-3/4 rounded" />
        </li>
      ))}
    </ul>
  );
}
