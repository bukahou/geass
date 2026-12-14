"use client";

/**
 * 音声的系列卡 —— 声纹 + 系列名 + 作者 · 几集 · 总时长 + 播放钮, 点了去第一集。
 * ⭐ 系列清单 (成系列 = 两集以上, 按集数多到少) 来自 /browse/voice/series, ⛔ 前端不拿列表自己按系列分组。
 * ⭐ 集数的量词 (音声「集」、喊麦「首」) 是后端按系列的类型给的 measureWord, ⛔ 前端不按库挑量词。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import type { VoiceSeries } from "@/api/v2/generated/model";
import { BlockSkeleton } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { formatDuration } from "@/components/work/format";
import { VoiceArt } from "@/components/voice/VoiceArt";
import s from "./Sections.module.css";

export function VoiceSeriesCard({ item }: { item: VoiceSeries }) {
  const t = useTranslations("voice");
  const w = useTranslations("work");
  return (
    <Link href={workHref("voice", item.firstEpisodeId)} className={s.vcard}>
      <VoiceArt id={item.firstEpisodeId} bars={30} className={s.vart} />
      <span className={s.vt}>
        <b>{item.series}</b>
        <small>{[item.author, t("countOf", { n: item.episodeCount, word: item.measureWord }), formatDuration(item.totalDurationSeconds, w)].filter(Boolean).join(" · ")}</small>
      </span>
      <span className={s.vplay} aria-hidden>
        <Play fill="currentColor" strokeWidth={0} />
      </span>
    </Link>
  );
}

export function VoiceSeriesGrid({ items }: { items: VoiceSeries[] | null }) {
  return (
    <div className={s.vgrid}>
      {/* 系列 = (出品方, 系列名): 不同出品方可以有同名系列, key 两者都带 */}
      {items ? items.map((x) => <VoiceSeriesCard key={`${x.studio ?? ""}#${x.series}`} item={x} />) : Array.from({ length: 4 }, (_, i) => <BlockSkeleton key={i} height={104} />)}
    </div>
  );
}
