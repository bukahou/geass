"use client";

/**
 * 音声作品页 /private/voice/{id} —— 纯音频, ⛔ 不用视频播放器 (B6)。
 *
 *   ┌──────────┐  音声 · 系列名
 *   │ 主视觉    │  作品名
 *   │ (按 id 着色)│  作者 · 第 2 集 · 33:33
 *   └──────────┘  [▶ 播放（按系列顺序）] [≡ 加入播放列表] [♡ 收藏]
 *                 #标签 #标签
 *   ┌ 简介 ───────────────┐ ┌ 同一系列 · 3 集 ───────┐
 *   │ (保留换行)           │ │ 1  上篇            33:33│
 *   └─────────────────────┘ │ 2  下篇 (本集, 强调色)    │
 *                           └────────────────────────┘
 *   其它相关组 (同题材 …)
 *
 * ⭐ 播放走全站音频播放器 (播放条 / 全屏页 / 媒体互斥 / 播放记录都现成)。
 * ⭐ 有系列就按系列顺序成队列, 从本集开始; 系列卡片不带播放地址 → 每一集轮到时才取 (Track.load),
 *   ⛔ 不为建队列把每一集的详情都拉一遍。
 * ⚠️ 系列顺序按集号; 缺集号的排最后 (实测「性感妈妈」有两集没有集号), 同号按 id。
 */
import Link from "next/link";
import { ListPlus, Play } from "lucide-react";
import { Badge, BlockSkeleton, Button, ChipRow, ScopeChip, SectionFailure, ShelfRow, useSection } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { RowList } from "@/components/browse/VoiceRows";
import { useTranslations } from "next-intl";
import { getVoiceRelated } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaCard, MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import s from "./Voice.module.css";
import { facetHref } from "@/components/shell/routes";
import { privateDomain } from "@/components/browse/domains";
import { WorkActions } from "@/components/work/WorkActions";
import { clock } from "@/components/music/clock";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { VoiceArt } from "./VoiceArt";

function voiceTrack(card: MediaCard, detail?: MediaDetail): Track {
  return {
    key: `voice-${card.mediaId}`,
    title: card.title,
    artist: card.author,
    coverUrl: card.coverUrl,
    src: detail?.episodes[0]?.url ?? "",
    durationSeconds: card.durationSeconds,
    kind: "voice",
    voiceId: card.mediaId,
    series: card.series,
    description: detail?.description,
    // ⛔ 不带 report / 不续播: 用户 2026-10-10 裁定音声暂不需要续播。
    //   (另: history 服务的 mediaType 白名单本就没有 voice, 报上去必然 400 —— 旧视频播放器路径一直如此)
    load: detail
      ? undefined
      : async () => {
          const d = await getMediaDetail("voice", card.mediaId);
          return { src: d.episodes[0]?.url ?? "", description: d.description };
        },
  };
}

/** 本集 + 同系列, 按集号排 (缺集号的最后) */
function seriesOrder(here: MediaCard, related?: RelatedResponse): MediaCard[] {
  const group = related?.groups.find((g) => g.key === "sameSeries");
  if (!group?.items.length) return [];
  return [here, ...group.items.filter((c) => c.mediaId !== here.mediaId)].sort(
    (a, b) => (a.episodeNo ?? 1e9) - (b.episodeNo ?? 1e9) || a.mediaId - b.mediaId,
  );
}

export function VoiceView({ mediaId }: { mediaId: number }) {
  const t = useTranslations("voice");
  const tw = useTranslations("work");
  const { state, reload } = useSection(async () => {
    const [detail, related] = await Promise.all([getMediaDetail("voice", mediaId), getVoiceRelated(mediaId).catch(() => undefined)]);
    return { detail, related };
  }, mediaId);
  const playQueue = usePlayerStore((st) => st.playQueue);
  const enqueue = usePlayerStore((st) => st.enqueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);

  if (state.status === "loading")
    return (
      <Wrap>
        <BlockSkeleton height={320} />
      </Wrap>
    );
  if (state.status === "failed")
    return (
      <Wrap>
        <SectionFailure onRetry={reload} />
      </Wrap>
    );
  const { detail, related } = state.data;
  const { card } = detail;
  const playable = !!detail.episodes[0]?.url;
  const series = seriesOrder(card, related);
  const queue = (series.length ? series : [card]).map((c) => voiceTrack(c, c.mediaId === card.mediaId ? detail : undefined));
  const hereIndex = Math.max(0, queue.findIndex((tr) => tr.voiceId === card.mediaId));
  const others = related?.groups.filter((g) => g.key !== "sameSeries" && g.items.length) ?? [];
  const meta = [
    card.author && t("author", { name: card.author }),
    card.episodeNo && t("episodeNo", { n: card.episodeNo }),
    card.durationSeconds && clock(card.durationSeconds),
  ].filter(Boolean) as string[];

  return (
    <Wrap>
      <section className={s.head}>
        <VoiceArt id={card.mediaId} title={card.title} series={card.series} big />
        <div className={s.info}>
          <div className={s.crumb}>
            <Link href={privateDomain.browseHref("voice")}>{t("label")}</Link>
            {card.series && (
              <>
                {" · "}
                <Link href={facetHref("voice", "series", card.series, tw("facet.series"))}>{card.series}</Link>
              </>
            )}
          </div>
          <h1>{card.title}</h1>
          {meta.length > 0 && <div className={s.meta}>{meta.join(" · ")}</div>}
          <div className={s.acts}>
            {playable ? (
              <>
                <Button variant="pri" onClick={() => playQueue(queue, hereIndex)}>
                  <Play fill="currentColor" strokeWidth={0} />
                  {series.length > 1 ? t("playSeries") : tw("play")}
                </Button>
                <Button
                  onClick={() => {
                    enqueue([queue[hereIndex]]);
                    toast(t("queued"));
                  }}
                >
                  <ListPlus />
                  {t("enqueue")}
                </Button>
              </>
            ) : (
              <Badge tone="line">{tw("unavailable")}</Badge>
            )}
            <WorkActions mediaType="voice" mediaId={card.mediaId} myState={detail.myState} multiEpisode={false} />
          </div>
          {detail.tags.length > 0 && (
            <ChipRow label={tw("tags")}>
              {detail.tags.map((tag) => (
                <ScopeChip key={tag.id} href={privateDomain.browseHref("voice", { tag: tag.id })}>
                  {tag.name}
                </ScopeChip>
              ))}
            </ChipRow>
          )}
        </div>
      </section>
      <div className={cn(s.cols, series.length > 1 && s.two)}>
        <section className={s.tile}>
          <h2>{t("intro")}</h2>
          {detail.description ? <p className={s.pre}>{detail.description}</p> : <p className={s.none}>{t("noIntro")}</p>}
        </section>
        {series.length > 1 && (
          <section className={s.tile}>
            <h2>
              {t("sameSeries")} <span>{t("episodes", { n: series.length })}</span>
            </h2>
            <ol className={s.series}>
              {series.map((c, i) => {
                const here = c.mediaId === card.mediaId;
                const playing = nowKey === `voice-${c.mediaId}`;
                const row = (
                  <>
                    <span className={s.no}>{c.episodeNo ?? "·"}</span>
                    <span style={{ minWidth: 0 }}>
                      <b className={cn((here || playing) && s.hl)}>{c.title}</b>
                      <small>{here ? t("thisOne") : c.author}</small>
                    </span>
                    <span className={s.no}>{c.durationSeconds ? clock(c.durationSeconds) : ""}</span>
                  </>
                );
                return (
                  <li key={c.mediaId}>
                    {here ? (
                      <button type="button" className={cn(s.row, s.here)} disabled={!playable} onClick={() => playQueue(queue, i)}>
                        {row}
                      </button>
                    ) : (
                      <Link href={`/private/voice/${c.mediaId}`} className={s.row}>
                        {row}
                      </Link>
                    )}
                  </li>
                );
              })}
            </ol>
          </section>
        )}
      </div>
      {others.map((g) => (
        <ShelfRow key={g.key} title={tw.has(`related.${g.key}`) ? tw(`related.${g.key}`) : g.label} sub={g.value} noArrows>
          <RowList items={g.items} />
        </ShelfRow>
      ))}
    </Wrap>
  );
}
