"use client";

/**
 * 专辑页 /music/album/{id} —— 封面 + 署名 + 曲目表, 点一首从那首开始放。
 *
 * ⭐ 歌手链接用详情属性里的【主歌手本名】(facet field=artist), ⛔ 不用卡片上的署名串:
 *   署名可能是"许嵩 & 黄龄", 拿它去按歌手筛选会一张都查不到 (契约写明)。
 * ⭐ 数据: 专辑详情一个端点给全 (曲目 = episodes, 带时长与 LRC 歌词); 推荐另起一次请求。
 * ⭐ 收藏不含音乐 (业务约定: 收藏接口不收 album), 所以这里没有收藏按钮。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import { getAlbumRelated } from "@/api/v2/generated/browse/browse";
import type { MediaDetail } from "@/api/v2/generated/model";
import { Badge, BlockSkeleton, Button, DeskCover, SectionFailure, useSection } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { currentTrack, usePlayerStore } from "@/store/playerStore";
import { RelatedRows } from "@/components/work/RelatedRows";
import { formatDuration, formatReleaseDate } from "@/components/work/format";
import { albumTracks } from "./albumTracks";
import { clock } from "./clock";
import s from "./Music.module.css";

export function AlbumView({ albumId }: { albumId: number }) {
  const { state, reload } = useSection(() => getMediaDetail("album", albumId));
  return (
    <Wrap>
      {state.status === "loading" && <BlockSkeleton height={300} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <AlbumBody detail={state.data} />}
      {state.status === "loaded" && <RelatedRows load={() => getAlbumRelated(albumId)} />}
    </Wrap>
  );
}

function AlbumBody({ detail }: { detail: MediaDetail }) {
  const t = useTranslations("music.album");
  const tw = useTranslations("work");
  const { card, episodes } = detail;
  const playQueue = usePlayerStore((st) => st.playQueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const tracks = albumTracks(detail);
  const total = episodes.reduce((sum, ep) => sum + (ep.durationSeconds ?? 0), 0);
  const primaryArtist = detail.facets.find((f) => f.field === "artist")?.value;
  const category = detail.facets.find((f) => f.field === "category")?.value;
  const meta = [formatReleaseDate(detail.releaseDate, tw), t("trackCount", { n: episodes.length }), formatDuration(total, tw), category].filter(Boolean);
  return (
    <>
      <section className={s.head}>
        <div>
          <DeskCover url={card.coverUrl} aspect={1} alt={card.title} />
        </div>
        <div className={s.headTx}>
          {card.albumType && <Badge tone="line">{t(`types.${card.albumType}`)}</Badge>}
          <h1>{card.title}</h1>
          <div className={s.by}>{primaryArtist ? <Link href={`/music/artist/${encodeURIComponent(primaryArtist)}`}>{card.artist || primaryArtist}</Link> : card.artist}</div>
          {meta.length > 0 && <div className={s.meta}>{meta.join(" · ")}</div>}
          {detail.description && <p className={s.desc}>{detail.description}</p>}
          {tracks.length > 0 && (
            <div className={s.acts}>
              <Button variant="pri" onClick={() => playQueue(tracks, 0)}>
                <Play fill="currentColor" strokeWidth={0} />
                {t("playAll")}
              </Button>
            </div>
          )}
        </div>
      </section>
      <ol className={s.songs}>
        {episodes.map((ep, i) => (
          <li key={ep.num}>
            <button type="button" className={`${s.song} ${s.plain}`} onClick={() => playQueue(tracks, i)} aria-current={nowKey === tracks[i].key ? "true" : undefined}>
              <span className={s.n}>{String(ep.num).padStart(2, "0")}</span>
              <span style={{ minWidth: 0 }}>
                <span className={s.ti} style={{ display: "block" }}>
                  {ep.title || card.title}
                </span>
                {card.artist && (
                  <span className={s.sub} style={{ display: "block" }}>
                    {card.artist}
                  </span>
                )}
              </span>
              <span className={s.du}>{ep.durationSeconds ? clock(ep.durationSeconds) : ""}</span>
            </button>
          </li>
        ))}
      </ol>
    </>
  );
}
