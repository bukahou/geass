/**
 * 横版卡 (16:9) —— 电影、剧集、接着看、私密的横版作品都用它。外层的链接决定点下去去哪 (与 MediaCardTile 同一个约定)。
 *
 * 三种画面:
 *   有横版剧照 (card.backdropUrl)  图铺满, 标题与副文案压在左下
 *   没有横版图、有封面 (动画等)     ⛔ 不把竖版封面硬裁成横的: 封面放大模糊铺底, 竖版封面完整地立在左边
 *                                  (占卡宽 37.5% = 16:9 的高 × 2:3), 字在右边
 *   什么图都没有                    按标题取色的渐变 + 首字 (与 DeskCover 同一个规则, 同一部作品处处同色)
 *
 * 角上的东西各有位置 (与 MediaCardTile 一致):
 *   右上 stat       评分等 (深色半透明)
 *   左上 highlight  强调色: 只给"正在进行"的事 (新集)
 *   左上 badge      深色半透明: 在追 / 自动 …
 *   底边 progress   看到哪 (0…1); 有它时字往上让一点
 *
 * ⭐ 封面比例与画法是纯展示判断; 用哪张图、有没有横版图都看后端给的字段, ⛔ 不按 coverUrl 推剧照地址。
 */
import type { CSSProperties } from "react";
import { Play } from "lucide-react";
import type { MediaCard } from "@/api/v2/generated/model";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import { Badge } from "./Badge";
import { hueOf } from "./DeskCover";
import { SIZES, imageAttrs } from "./image";
import { cn } from "./cn";
import s from "./LandscapeCard.module.css";

interface LandscapeCardProps {
  card: MediaCard;
  subtitle?: string | SubtitlePart[];
  stat?: string;
  badge?: string;
  highlight?: string;
  /** 底部进度 0…1 */
  progress?: number;
  /** 这张卡显示多宽 (见 image.ts 的 SIZES); 缺省按片架里的横版卡 */
  sizes?: string;
  /** 大一号的字 (一行三张的大卡) */
  large?: boolean;
  className?: string;
}

export function LandscapeCard({ card, subtitle, stat, badge, highlight, progress, sizes = SIZES.landscape, large, className }: LandscapeCardProps) {
  const backdrop = card.backdropUrl ?? "";
  const poster = !backdrop && card.coverUrl !== "";
  const none = !backdrop && !poster;
  const sub =
    subtitle === undefined ? null : typeof subtitle === "string" ? subtitle : subtitle.map((x) => x.text).join(" · ");
  return (
    <div className={cn(s.card, poster && s.po, large && s.large, className)}>
      <div className={s.frame} style={{ "--h": hueOf(card.title) } as CSSProperties}>
        {backdrop && <img {...imageAttrs(backdrop, sizes)} alt="" loading="lazy" decoding="async" className={s.img} />}
        {poster && (
          <>
            <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" aria-hidden loading="lazy" decoding="async" className={s.backing} />
            <img {...imageAttrs(card.coverUrl, SIZES.poster)} alt="" loading="lazy" decoding="async" className={s.poster} />
          </>
        )}
        {none && <b className={s.initial} aria-hidden>{[...card.title][0]}</b>}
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
