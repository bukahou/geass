"use client";

/**
 * 横版卡 (3D / 短剧: 封面本来就是 16:9 / 4:3; 「接着看」「没看完的」用横版剧照) —— 标题压在左下, 可带左上记号与进度线。
 * ⭐ 外层的链接由调用方包; still = 用横版剧照 (backdropUrl, 后端给的第一张剧照), 没有就用封面。
 * ⭐ 音声没有封面 (「接着看」里会出现): 画音声主视觉 (按 id 配色的声纹), 与播放条 / 作品页同一张。
 */
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { Badge, SIZES, imageAttrs } from "@/components/desk";
import { VoiceArt } from "@/components/voice/VoiceArt";
import { cn } from "@/components/desk/cn";
import { headlineOf, wideMeta } from "./cardText";
import { useCardMode } from "./cardMode";
import { Progress, type PrivateCardProps } from "./JacketCard";
import s from "./Cards.module.css";

interface WideCardProps extends PrivateCardProps {
  still?: boolean;
  /** 换掉缺省的副文案 (「接着看」: 番号 · 还剩 12 分钟) */
  sub?: string;
}

export function WideCard({ card, badge, highlight, progress, still, sub }: WideCardProps) {
  const t = useTranslations("private.card");
  const mode = useCardMode();
  const img = (still && card.backdropUrl) || card.coverUrl;
  const vol = mode.volume && card.volume !== undefined ? t("episodeN", { n: card.volume }) : undefined;
  const marks = [highlight && { tone: "ac" as const, text: highlight }, vol && { tone: "ink" as const, text: vol }, badge && { tone: "ink" as const, text: badge }].filter(Boolean) as { tone: "ac" | "ink"; text: string }[];
  return (
    <div className={s.wide}>
      <span className={s.wframe}>
        {img ? (
          <img {...imageAttrs(img, SIZES.landscape)} alt="" loading="lazy" decoding="async" />
        ) : (
          card.mediaType === "voice" && <VoiceArt id={card.mediaId} bars={30} className={s.vart} />
        )}
        <span className={s.go} aria-hidden>
          <Play fill="currentColor" strokeWidth={0} />
        </span>
        {marks.length > 0 && (
          <span className={s.tl}>
            {marks.map((m) => (
              <Badge key={m.text} tone={m.tone}>
                {m.text}
              </Badge>
            ))}
          </span>
        )}
        <span className={cn(s.wt, progress !== undefined && s.up)}>
          <b>{headlineOf(card, t)}</b>
          <small>{sub ?? wideMeta(card, t)}</small>
        </span>
        {progress !== undefined && <Progress value={progress} />}
      </span>
    </div>
  );
}
