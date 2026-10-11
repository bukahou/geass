/**
 * 货架 / 网格里的一张卡: 封面 + 标题 (最多两行) + 一行副文案 + 封面右下角数字。真理源: 设计稿 .card。
 *
 * ⭐ 吃的是 v2 的 MediaCard —— "一张卡走天下", 不分类型。
 * ⭐ 副文案由调用方决定说什么 (更新时间 / 类型 / 评分), 卡片自己不猜 ——
 *   同一张卡在"正在看"和"最新入库"里要说的话不一样, 那是页面的知识不是卡片的。
 */
import type { MediaCard } from "@/api/v2/generated/model";
import type { SubtitlePart } from "@/components/video/cardSubtitle";
import { DeskCover } from "./DeskCover";
import { coverAspect } from "./mediaType";
import { cn } from "./cn";

interface MediaCardTileProps {
  card: MediaCard;
  /** 一行副文案; 传分段时 hl 段琥珀高亮 (「更新至 N 集」) */
  subtitle?: string | SubtitlePart[];
  /** 封面右下角的数字 (★ 评分 / 集数 / 时长), 压在底部暗色渐变上; 有进度条时不显示 */
  stat?: string;
  /** 封面右上角的中性角标 (来源 / 集数) */
  badge?: string;
  /** 封面左上角的琥珀角标 —— ⭐ 只给"正在进行"的事 (新集), ⛔ 不当装饰 */
  highlight?: string;
  /** 底部进度条 0…1 */
  progress?: number;
  className?: string;
}

export function MediaCardTile({ card, subtitle, stat, badge, highlight, progress, className }: MediaCardTileProps) {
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
        {stat && progress === undefined && (
          <div className="pointer-events-none absolute inset-x-0 bottom-0 flex justify-end rounded-b-cover bg-gradient-to-b from-transparent to-black/60 px-2 pb-1.5 pt-5">
            <span className="font-mono text-numeric text-white">{stat}</span>
          </div>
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
        {/* ⭐ 两行 + 固定最小高度: 同一行的卡片副文案对齐在同一条基线上 (设计稿 .title) */}
        <span className="line-clamp-2 min-h-[2.9em] text-card-title font-medium leading-[1.45] text-ink group-hover:text-accent-text">{card.title}</span>
        {subtitle && subtitle.length > 0 && (
          <span className="truncate text-card-sub text-faint">
            {typeof subtitle === "string"
              ? subtitle
              : subtitle.map((x, i) => (
                  <span key={i}>
                    {i > 0 && " · "}
                    <span className={x.hl ? "text-accent-text" : undefined}>{x.text}</span>
                  </span>
                ))}
          </span>
        )}
      </div>
    </div>
  );
}
