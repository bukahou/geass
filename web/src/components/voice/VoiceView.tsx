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
 *   └─────────────────────┘ │ 2  下篇 (本集, 琥珀底)    │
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
import { useTranslations } from "next-intl";
import { getVoiceRelated } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaCard, MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { facetHref } from "@/components/shell/routes";
import { privateDomain } from "@/components/browse/domains";
import { WorkActions } from "@/components/work/WorkActions";
import { clock } from "@/components/music/clock";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { VoiceArt } from "./VoiceArt";

/** 续播点: 听过一部分且没听完才续 */
const resumeAt = (d: MediaDetail) => (d.myState && !d.myState.isCompleted ? d.myState.watchedSeconds : undefined);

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
    startAt: detail ? resumeAt(detail) : undefined,
    // ⚠️ 不带 report: history 服务的 mediaType 白名单没有 voice (internal/history/model.go),
    //   报上去必然 400 —— 旧的视频播放器路径一直这样静默失败, 音声从来没进过历史。
    //   要不要让音声进「继续看」/ 历史是待定的后端改动; 白名单加上之后这里补一行即可。
    load: detail
      ? undefined
      : async () => {
          const d = await getMediaDetail("voice", card.mediaId);
          return { src: d.episodes[0]?.url ?? "", description: d.description, startAt: resumeAt(d) };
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
  const playQueue = usePlayerStore((s) => s.playQueue);
  const enqueue = usePlayerStore((s) => s.enqueue);
  const nowKey = usePlayerStore((s) => currentTrack(s)?.key);

  if (state.status === "loading") return <VoiceSkeleton />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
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
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-7 px-4 py-6 min-[900px]:px-8">
      <section className="flex flex-col gap-6 min-[900px]:flex-row min-[900px]:items-end min-[900px]:gap-8">
        <div className="w-full max-w-[320px] shrink-0 overflow-hidden rounded-card shadow-[0_16px_40px_rgba(0,0,0,.25)] min-[900px]:w-[260px]">
          <VoiceArt id={card.mediaId} title={card.title} series={card.series} big />
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          <div className="text-card-sub text-faint">
            <Link href={privateDomain.browseHref("voice")} className="hover:text-accent-text">
              {t("label")}
            </Link>
            {card.series && (
              <>
                {" · "}
                <Link href={facetHref("voice", "series", card.series, tw("facet.series"))} className="hover:text-accent-text">
                  {card.series}
                </Link>
              </>
            )}
          </div>
          <h1 className="font-serif text-[30px] font-black leading-snug text-ink text-balance">{card.title}</h1>
          {meta.length > 0 && (
            <div className="flex flex-wrap gap-x-3.5 gap-y-1 text-caption text-muted">
              {meta.map((m) => (
                <span key={m}>{m}</span>
              ))}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2">
            {playable ? (
              <>
                <button
                  type="button"
                  onClick={() => playQueue(queue, hereIndex)}
                  className="inline-flex items-center gap-2 rounded-full bg-cta-fill px-5 py-2 text-row-title font-semibold text-cta-ink"
                >
                  <Play className="size-4 fill-current" />
                  {series.length > 1 ? t("playSeries") : tw("play")}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    enqueue([queue[hereIndex]]);
                    toast(t("queued"));
                  }}
                  className="inline-flex items-center gap-1.5 rounded-full border-[0.5px] border-line px-4 py-2 text-row-title text-muted hover:text-ink"
                >
                  <ListPlus className="size-4" />
                  {t("enqueue")}
                </button>
              </>
            ) : (
              <span className="text-caption text-faint">{tw("unavailable")}</span>
            )}
            <WorkActions mediaType="voice" mediaId={card.mediaId} myState={detail.myState} multiEpisode={false} onPlay={() => {}} showPlay={false} showFollow={false} />
          </div>
          {detail.tags.length > 0 && (
            <ul className="flex flex-wrap gap-1.5">
              {detail.tags.map((tag) => (
                <li key={tag.id}>
                  <Link href={privateDomain.browseHref("voice", { tag: tag.id })} className="inline-block rounded-full bg-sunken px-2.5 py-0.5 text-card-sub text-ink hover:bg-line">
                    {tag.name}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <div className={cn("grid items-start gap-5", series.length > 1 && "min-[900px]:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]")}>
        <section className="rounded-card border-[0.5px] border-line bg-raised p-4">
          <h2 className="eyebrow mb-2.5">{t("intro")}</h2>
          {detail.description ? (
            <p className="max-w-[72ch] whitespace-pre-wrap text-row-title leading-[1.95] text-ink">{detail.description}</p>
          ) : (
            <p className="text-caption text-faint">{t("noIntro")}</p>
          )}
        </section>
        {series.length > 1 && (
          <section className="rounded-card border-[0.5px] border-line bg-raised p-4">
            <div className="mb-2 flex items-baseline gap-2">
              <h2 className="font-serif text-section font-extrabold text-ink">{t("sameSeries")}</h2>
              <span className="text-caption text-faint">
                {card.series} · {t("episodes", { n: series.length })}
              </span>
            </div>
            <ol className="flex flex-col">
              {series.map((c, i) => {
                const here = c.mediaId === card.mediaId;
                const playing = nowKey === `voice-${c.mediaId}`;
                const row = (
                  <>
                    <span className="text-right font-mono text-numeric text-faint">{c.episodeNo ?? "·"}</span>
                    <span className="flex min-w-0 flex-col">
                      <span className={cn("truncate text-row-title", here || playing ? "font-semibold text-accent-text" : "text-ink")}>{c.title}</span>
                      <span className="truncate text-card-sub text-faint">{here ? t("thisOne") : c.author}</span>
                    </span>
                    <span className="font-mono text-numeric text-faint">{c.durationSeconds ? clock(c.durationSeconds) : ""}</span>
                  </>
                );
                const cls = cn("grid w-full grid-cols-[1.5rem_1fr_auto] items-center gap-3 rounded-[10px] px-2 py-2.5 text-left hover:bg-sunken", here && "bg-accent-soft");
                return (
                  <li key={c.mediaId}>
                    {here ? (
                      <button type="button" className={cls} disabled={!playable} onClick={() => playQueue(queue, i)}>
                        {row}
                      </button>
                    ) : (
                      <Link href={`/private/voice/${c.mediaId}`} className={cls}>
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
        <section key={g.key} className="flex flex-col gap-3">
          <div className="flex items-baseline gap-2">
            <h2 className="font-serif text-section font-extrabold text-ink">{g.label}</h2>
            {g.value && <span className="text-caption text-faint">{g.value}</span>}
          </div>
          <div className="grid gap-x-5 gap-y-1 rounded-card border-[0.5px] border-line bg-raised p-3 min-[900px]:grid-cols-2">
            {g.items.map((c, i) => (
              <Link key={c.mediaId} href={`/private/voice/${c.mediaId}`} className="flex items-center gap-3 rounded-[10px] px-2 py-2.5 hover:bg-sunken">
                <span className="w-6 shrink-0 text-right font-mono text-numeric text-faint">{c.episodeNo ?? i + 1}</span>
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate text-row-title text-ink">{c.title}</span>
                  <span className="truncate text-card-sub text-faint">{[c.series, c.author].filter(Boolean).join(" · ")}</span>
                </span>
                <span className="font-mono text-numeric text-faint">{c.durationSeconds ? clock(c.durationSeconds) : ""}</span>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function VoiceSkeleton() {
  return (
    <div className="mx-auto flex w-full max-w-[1600px] gap-8 px-4 py-6 min-[900px]:px-8" aria-busy="true">
      <div className="skeleton aspect-square w-[260px] shrink-0 rounded-card" />
      <div className="flex flex-1 flex-col justify-end gap-3">
        <div className="skeleton h-8 w-2/3 rounded" />
        <div className="skeleton h-4 w-1/3 rounded" />
      </div>
    </div>
  );
}
