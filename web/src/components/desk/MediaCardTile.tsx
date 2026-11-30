/**
 * 货架 / 网格里的一张卡: 封面 + 标题 (两行) + 一行副文案。
 *
 * ⭐ 吃的是 v2 的 MediaCard —— "一张卡走天下", 不分类型。
 * ⭐ 副文案由调用方决定说什么, 卡片自己不猜 —— 同一张卡在不同列表里要说的话不一样。
 * ⭐ 悬停: 浮起 + 中间出播放钮 (触屏没有悬停, 不出)。外层的链接决定点下去去哪。
 *
 * 角上的东西各有位置:
 *   右上 stat       评分 / 集数 / 时长 (深色半透明)
 *   左上 highlight  强调色: 只给"正在进行"的事 (新集)
 *   左上 badge      深色半透明: 来源 / 在追 …
 *   底边 progress   看到哪 (0…1)
 */
import { Play } from "lucide-react";
import type { MediaCard } from "@/api/v2/generated/model";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import { Badge } from "./Badge";
import { DeskCover } from "./DeskCover";
import { coverAspect } from "./mediaType";
import { cn } from "./cn";
import s from "./Card.module.css";

interface MediaCardTileProps {
  card: MediaCard;
  /** 一行副文案; 传分段时 hl 段用强调色 (「更新至 N 集」) */
  subtitle?: string | SubtitlePart[];
  stat?: string;
  badge?: string;
  highlight?: string;
  /** 底部进度 0…1 */
  progress?: number;
  /** 不出播放钮 (点下去不是播放的地方, 如歌手) */
  noPlay?: boolean;
  /** 榜单名次 (标题左边一个大数字) */
  rank?: number;
  className?: string;
}

export function MediaCardTile({ card, subtitle, stat, badge, highlight, progress, noPlay, rank, className }: MediaCardTileProps) {
  const text = (
    <>
      <div className={s.title}>{card.title}</div>
      {subtitle && subtitle.length > 0 && (
        <div className={s.sub}>
          {typeof subtitle === "string"
            ? subtitle
            : subtitle.map((x, i) => (
                <span key={i}>
                  {i > 0 && " · "}
                  <span className={x.hl ? s.hl : undefined}>{x.text}</span>
                </span>
              ))}
        </div>
      )}
    </>
  );
  return (
    <div className={cn(s.card, className)}>
      <div className={s.frame}>
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
        {!noPlay && (
          <span className={s.go} aria-hidden>
            <Play fill="currentColor" strokeWidth={0} />
          </span>
        )}
        {(highlight || badge) && (
          <span className={s.tl}>
            {highlight && <Badge tone="ac">{highlight}</Badge>}
            {badge && <Badge tone="ink">{badge}</Badge>}
          </span>
        )}
        {stat && (
          <span className={s.tr}>
            <Badge tone="ink">{stat}</Badge>
          </span>
        )}
        {progress !== undefined && (
          <span className={s.prog} aria-hidden>
            <i style={{ width: `${Math.min(Math.max(progress, 0), 1) * 100}%` }} />
          </span>
        )}
      </div>
      {rank !== undefined ? (
        <div className={s.rank}>
          <span className={s.k}>{rank}</span>
          <div style={{ minWidth: 0 }}>{text}</div>
        </div>
      ) : (
        text
      )}
    </div>
  );
}
