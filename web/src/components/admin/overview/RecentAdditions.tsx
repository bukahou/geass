"use client";

/** 最近入库 (只有公开片库): 按宽度排满整整两行, 多出来的不渲染。点一部打开它的侧板 */
import Link from "next/link";
import type { AdminAddedWork } from "@/api/v2/generated/model";
import { ASPECT, DeskCover, SIZES, useMediaTypeLabel } from "@/components/desk";
import { worksHref } from "../adminPath";
import { adminTypeName, monthDayText } from "../format";
import { OpenWorkLink } from "../OpenWorkLink";
import { useElementWidth } from "../chart/useElementWidth";
import { Panel } from "../Panel";
import grid from "../PageGrid.module.css";
import s from "./Overview.module.css";

const ROWS = 2;
const GAP = 12;
const MIN_POSTER = 112;

/** 一行放几张: 每张至少 MIN_POSTER 宽, 窄屏固定 3 张 */
function postersPerRow(width: number): number {
  return width < 480 ? 3 : Math.max(3, Math.floor((width + GAP) / (MIN_POSTER + GAP)));
}

export function RecentAdditions({ works, className }: { works: AdminAddedWork[]; className?: string }) {
  const typeLabel = useMediaTypeLabel();
  const [ref, width] = useElementWidth<HTMLDivElement>();
  const perRow = postersPerRow(width);
  return (
    <Panel
      title="最近入库"
      sub="只列公开片库"
      className={className}
      right={
        <Link href={worksHref({ scope: "all" })} className={grid.more}>
          全部作品
        </Link>
      }
    >
      <div ref={ref} className={s.posters} style={{ gridTemplateColumns: `repeat(${perRow}, minmax(0, 1fr))`, gap: `14px ${GAP}px` }}>
        {works.slice(0, perRow * ROWS).map((w) => (
          <OpenWorkLink key={`${w.mediaType}:${w.mediaId}`} mediaType={w.mediaType} mediaId={w.mediaId} title={w.title}>
            <DeskCover url={w.coverUrl} aspect={ASPECT.poster} alt={w.title} sizes={SIZES.thumb} className={s.cover} />
            <b>{w.title}</b>
            <small>
              {adminTypeName(w.mediaType, typeLabel)} · {monthDayText(w.addedAt)}
            </small>
          </OpenWorkLink>
        ))}
      </div>
      {works.length === 0 && <p className={s.none}>还没有作品</p>}
    </Panel>
  );
}
