/**
 * 货架 / 网格里的一张卡: 封面 + 标题 + 一行副文案。真理源: iOS `MediaCardTile`。
 *
 * ⭐ 吃的是 v2 的 MediaCard —— "一张卡走天下", 不分类型。
 * ⭐ 副文案由调用方决定说什么 (更新时间 / 类型 / 评分), 卡片自己不猜 ——
 *   同一张卡在"正在看"和"最新入库"里要说的话不一样, 那是页面的知识不是卡片的。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import { DeskCover } from "./DeskCover";
import { coverAspect } from "./mediaType";
import { cn } from "./cn";

interface MediaCardTileProps {
  card: MediaCard;
  subtitle?: string;
  /** 封面右上角的中性角标 (集数) */
  badge?: string;
  /** 封面左上角的琥珀角标 —— ⭐ 只给"正在进行"的事 (新集), ⛔ 不当装饰 */
  highlight?: string;
  /** 底部进度条 0…1 */
  progress?: number;
  className?: string;
}

export function MediaCardTile({ card, subtitle, badge, highlight, progress, className }: MediaCardTileProps) {
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      {/* ⭐ 悬停微浮起 —— 网页的可点提示。由外层链接的 group 驱动, 卡片自己不知道自己可点 */}
      <div className="relative transition-transform duration-200 group-hover:-translate-y-1 motion-reduce:transition-none motion-reduce:group-hover:translate-y-0">
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
        {badge && (
          <span className="absolute right-1.5 top-1.5 rounded bg-black/55 px-1.5 py-0.5 font-mono text-numeric text-white">
            {badge}
          </span>
        )}
        {highlight && (
          <span className="absolute left-1.5 top-1.5 rounded bg-accent px-1.5 py-0.5 text-card-sub font-semibold text-white">
            {highlight}
          </span>
        )}
        {progress !== undefined && (
          <div className="absolute inset-x-0 bottom-0 h-[3px] overflow-hidden rounded-b-cover bg-white/25">
            <div
              className="h-full bg-accent"
              style={{ width: `${Math.min(Math.max(progress, 0), 1) * 100}%` }}
            />
          </div>
        )}
      </div>
      <div className="flex min-w-0 flex-col gap-px">
        <span className="truncate text-card-title font-medium text-ink group-hover:text-accent-text">{card.title}</span>
        {subtitle && <span className="truncate text-card-sub text-faint">{subtitle}</span>}
      </div>
    </div>
  );
}
