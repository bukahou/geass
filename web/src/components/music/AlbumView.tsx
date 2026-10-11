"use client";

/**
 * 专辑页 /music/album/{id} —— 封面 + 署名 + 曲目表, 点一首从那首开始放。
 *
 *   ┌──────┐  单曲
 *   │ 封面 │  揽仙歌                          ← 衬线大标题
 *   │      │  许嵩 · 2025 年 4 月 14 日 · 1 首 · 4 分钟 · 古风
 *   └──────┘  [▶ 播放全部]
 *   ┌ 01 [▣] 揽仙歌 / 许嵩            4:15 ┐   ← 曲目放在卡片里 (设计稿), 正在放的那一首用琥珀
 *   └──────────────────────────────────┘
 *   相关推荐 (后端分组)
 *
 * ⭐ 歌手链接用详情属性里的【主歌手本名】(facet field=artist), ⛔ 不用卡片上的署名串:
 *   署名可能是"许嵩 & 黄龄", 拿它去按歌手筛选会一张都查不到 (契约写明)。
 * ⭐ 数据: 专辑详情一个端点给全 (曲目 = episodes, 带时长与 LRC 歌词); 推荐另起一次请求。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import { getAlbumRelated } from "@/api/v2/generated/browse/browse";
import type { MediaDetail } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { RelatedGroups } from "@/components/work/RelatedGroups";
import { formatDuration, formatReleaseDate } from "@/components/work/format";

export function AlbumView({ albumId }: { albumId: number }) {
  const { state, reload } = useSection(() => getMediaDetail("album", albumId));
  return (
    // 与其它页同宽 (设计稿全宽, 2026-10-11 验收)
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
      {state.status === "loading" && <AlbumSkeleton />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <AlbumBody detail={state.data} />}
      {state.status === "loaded" && <RelatedGroups mediaType="album" load={() => getAlbumRelated(albumId)} />}
    </div>
  );
}

function AlbumBody({ detail }: { detail: MediaDetail }) {
  const t = useTranslations("music.album");
  const tw = useTranslations("work");
  const { card, episodes } = detail;
  const playQueue = usePlayerStore((s) => s.playQueue);
  const nowKey = usePlayerStore((s) => currentTrack(s)?.key);

  const tracks: Track[] = episodes.map((ep) => ({
    key: `${card.mediaId}-${ep.num}`,
    title: ep.title || card.title,
    artist: card.artist,
    coverUrl: card.coverUrl,
    src: ep.url,
    durationSeconds: ep.durationSeconds,
    lyrics: ep.lyrics,
    albumId: card.mediaId,
    albumTitle: card.title,
  }));
  const total = episodes.reduce((sum, ep) => sum + (ep.durationSeconds ?? 0), 0);
  const primaryArtist = detail.facets.find((f) => f.field === "artist")?.value;
  const category = detail.facets.find((f) => f.field === "category")?.value;
  const meta = [
    formatReleaseDate(detail.releaseDate, tw),
    t("trackCount", { n: episodes.length }),
    formatDuration(total, tw),
    category,
  ].filter(Boolean);

  return (
    <>
      <section className="flex flex-col gap-6 min-[640px]:flex-row min-[640px]:items-start">
        <div className="w-48 shrink-0 overflow-hidden rounded-cover shadow-lg min-[640px]:w-56">
          <DeskCover url={card.coverUrl} aspect={1} alt={card.title} />
        </div>
        <div className="flex min-w-0 flex-col gap-2">
          {card.albumType && <span className="eyebrow">{t(`types.${card.albumType}`)}</span>}
          <h1 className="font-serif text-page font-black leading-tight text-ink">{card.title}</h1>
          <p className="text-row-title text-ink">
            {primaryArtist ? (
              <Link href={`/music/artist/${encodeURIComponent(primaryArtist)}`} className="font-semibold hover:underline">
                {card.artist || primaryArtist}
              </Link>
            ) : (
              card.artist
            )}
          </p>
          {meta.length > 0 && <p className="text-caption text-muted">{meta.join(" · ")}</p>}
          {detail.description && (
            <p className="max-w-[65ch] whitespace-pre-line text-caption leading-relaxed text-muted">{detail.description}</p>
          )}
          {tracks.length > 0 && (
            <button
              type="button"
              onClick={() => playQueue(tracks, 0)}
              className="mt-2 inline-flex w-fit items-center gap-1.5 rounded-full bg-cta-fill px-5 py-2 text-row-title font-semibold text-cta-ink"
            >
              <Play className="size-4 fill-current" />
              {t("playAll")}
            </button>
          )}
        </div>
      </section>

      <ol className="lift flex flex-col rounded-card border-[0.5px] border-line bg-raised p-2">
        {episodes.map((ep, i) => {
          const playing = nowKey === tracks[i].key;
          return (
            <li key={ep.num}>
              <button
                type="button"
                onClick={() => playQueue(tracks, i)}
                aria-current={playing ? "true" : undefined}
                className={cn(
                  "grid w-full grid-cols-[2rem_auto_1fr_auto] items-center gap-3 rounded-panel px-3 py-2 text-left hover:bg-sunken",
                  playing && "bg-accent-soft",
                )}
              >
                <span className={cn("font-mono text-numeric", playing ? "text-accent-text" : "text-faint")}>
                  {String(ep.num).padStart(2, "0")}
                </span>
                <span className="w-9 overflow-hidden rounded-[4px]">
                  <DeskCover url={card.coverUrl} aspect={1} alt="" />
                </span>
                <span className="flex min-w-0 flex-col">
                  <span className={cn("truncate text-row-title", playing ? "font-semibold text-accent-text" : "text-ink")}>{ep.title || card.title}</span>
                  {card.artist && <span className="truncate text-card-sub text-faint">{card.artist}</span>}
                </span>
                <span className="font-mono text-numeric text-faint">{clock(ep.durationSeconds)}</span>
              </button>
            </li>
          );
        })}
      </ol>
    </>
  );
}

function clock(sec?: number): string {
  if (!sec || sec <= 0) return "";
  return `${Math.floor(sec / 60)}:${String(Math.floor(sec % 60)).padStart(2, "0")}`;
}

function AlbumSkeleton() {
  return (
    <div className="flex flex-col gap-6 min-[640px]:flex-row min-[640px]:items-start" aria-busy="true">
      <div className="skeleton aspect-square w-48 shrink-0 rounded-cover min-[640px]:w-56" />
      <div className="flex flex-1 flex-col gap-3">
        <div className="skeleton h-3 w-16 rounded" />
        <div className="skeleton h-8 w-2/3 rounded" />
        <div className="skeleton h-4 w-1/3 rounded" />
      </div>
    </div>
  );
}
