"use client";

/**
 * 竖版海报卡 (AV / 里番) —— 封套只露右边的正面 (379:538), 字在下面:
 *   AV    主演名 (一行)          番号 (等宽) · 年份
 *   里番  片名 (最多两行)        制作 · 年份
 * 悬停时底部浮出完整片名 (最多四行) 与播放钮。可带左上记号 (在追 / 「新 +N」用强调色)、右上卷号、底边进度线。
 * ⭐ 外层的链接由调用方包 (与 ShapedCard 的其余卡同一个约定); 页面级的写法 (大字写片名 / 标卷号) 见 cardMode。
 */
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { Badge } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { castHeadline, headlineOf, jacketMeta, workTitleOf } from "./cardText";
import { useCardMode } from "./cardMode";
import { JacketImage } from "./JacketImage";
import s from "./Cards.module.css";

export interface PrivateCardProps {
  card: MediaCard;
  badge?: string;
  /** 强调色记号 (「新 +2」) */
  highlight?: string;
  /** 底边进度 0…1 */
  progress?: number;
}

export function JacketCard({ card, badge, highlight, progress }: PrivateCardProps) {
  const t = useTranslations("private.card");
  const mode = useCardMode();
  const byTitle = mode.lead === "title";
  const meta = jacketMeta(card);
  return (
    <div className={s.jacket}>
      <span className={s.jframe}>
        <JacketImage url={card.coverUrl} alt={card.title} />
        {(highlight || badge) && (
          <span className={s.tl}>
            {highlight && <Badge tone="ac">{highlight}</Badge>}
            {badge && <Badge tone="ink">{badge}</Badge>}
          </span>
        )}
        {mode.volume && card.volume !== undefined && <span className={s.vol}>{t("volumeN", { n: card.volume })}</span>}
        <span className={s.over} aria-hidden>
          <b>{card.title}</b>
        </span>
        <span className={s.go} aria-hidden>
          <Play fill="currentColor" strokeWidth={0} />
        </span>
        {progress !== undefined && <Progress value={progress} />}
      </span>
      <b className={cn(s.jt, byTitle ? s.ti : castHeadline(card) && s.one)}>{byTitle ? workTitleOf(card) : headlineOf(card, t)}</b>
      <span className={s.jm}>
        {meta.code && <code>{meta.code}</code>}
        {meta.code && meta.rest && " · "}
        {meta.rest}
      </span>
    </div>
  );
}

export function Progress({ value }: { value: number }) {
  return (
    <span className={s.prog} aria-hidden>
      <i style={{ width: `${Math.min(Math.max(value, 0), 1) * 100}%` }} />
    </span>
  );
}
