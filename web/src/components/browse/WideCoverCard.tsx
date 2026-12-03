/**
 * 横版封面卡 —— 封面本身就是横的那几类 (AV / 里番 3:2, 3D / 短片 16:9): 画框按这一类封面的原比例, 字压在图的左下。
 *
 * ⭐ 与 LandscapeCard 同一套样子 (压暗的底边、悬停浮起出播放钮、角上的记号), 差别只在画框比例与图怎么放:
 *   这里的图就是封面, 交给 DeskCover —— 少数比例不合的封面 (里番约 16% 是竖版) 完整显示 + 模糊背衬, ⛔ 不硬裁。
 * ⭐ 用哪一种卡由领域配置 (TypeSource.card) 决定, 这里只管画。
 */
import { Play } from "lucide-react";
import type { MediaCard } from "@/api/v2/generated/model";
import { Badge, DeskCover, SIZES, coverAspect } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import s from "./WideCoverCard.module.css";

interface WideCoverCardProps {
  card: MediaCard;
  subtitle?: string | SubtitlePart[];
  stat?: string;
  badge?: string;
  highlight?: string;
  /** 底部进度 0…1 */
  progress?: number;
  sizes?: string;
}

export function WideCoverCard({ card, subtitle, stat, badge, highlight, progress, sizes = SIZES.landscape }: WideCoverCardProps) {
  const sub = subtitle === undefined ? null : typeof subtitle === "string" ? subtitle : subtitle.map((x) => x.text).join(" · ");
  return (
    <div className={s.card}>
      <div className={s.frame}>
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} sizes={sizes} className={s.cover} />
        <span className={s.go} aria-hidden>
          <Play fill="currentColor" strokeWidth={0} />
        </span>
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
        <span className={cn(s.text, progress !== undefined && s.up)}>
          <b>{card.title}</b>
          {sub && <small>{sub}</small>}
        </span>
        {progress !== undefined && (
          <span className={s.prog} aria-hidden>
            <i style={{ width: `${Math.min(Math.max(progress, 0), 1) * 100}%` }} />
          </span>
        )}
      </div>
    </div>
  );
}
