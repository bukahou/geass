"use client";

/**
 * 专辑页 /music/album/{id}: 深色头部 (封面的氛围色) → 曲目 + 歌词 → 同一歌手 (及后端给的其它相关组)。
 *
 * ⭐ 歌手链接用详情属性里的【主歌手本名】(facet field=artist), ⛔ 不用卡片上的署名串:
 *   署名可能是"许嵩 & 黄龄", 拿它去按歌手筛选会一张都查不到 (契约写明)。署名旁的小头像取自歌手目录, 取不到就不画。
 * ⭐ 数据: 专辑详情一个端点给全 (曲目 = episodes, 带时长与 LRC 歌词); 相关另起一次请求。
 * ⭐ 不存在的专辑 (后端 not_found) 显示站内统一的「找不到」(与地址不存在同一个样子)。
 * ⭐ 收藏不含音乐 (业务约定: 收藏接口不收 album), 所以这里没有收藏按钮; 能「加入片单」(整张专辑, 单曲不行)。
 */
import Link from "next/link";
import { useMemo } from "react";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { isNotFound } from "@/api/core/error";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail } from "@/api/v2/generated/model";
import { Button, DeskCover, SIZES, SectionFailure, useSection } from "@/components/desk";
import { CollectButton } from "@/components/collections/CollectButton";
import { useWorkCollections } from "@/components/collections/useWorkCollections";
import { useCrumbs } from "@/components/shell/chrome";
import { formatDuration, formatReleaseDate } from "@/components/work/format";
import { usePlayerStore } from "@/store/playerStore";
import { albumTracks } from "./albumTracks";
import { AlbumTracks } from "./AlbumTracks";
import { AlbumRelated } from "./AlbumRelated";
import { HeadKind, HeadMeta, MusicHead } from "./MusicHead";
import { MusicHeadSkeleton } from "./MusicHeadSkeleton";
import { findArtist } from "./musicData";
import h from "./MusicHead.module.css";
import s from "./Music.module.css";

export function AlbumView({ albumId }: { albumId: number }) {
  const { state, reload } = useSection(async () => {
    try {
      return await getMediaDetail("album", albumId);
    } catch (e) {
      // 不存在 = 正常的结果, 其余失败照常重试
      if (isNotFound(e)) return null;
      throw e;
    }
  });
  if (state.status === "loaded" && !state.data) return <NotFoundView />;
  return <AlbumPage albumId={albumId} detail={state.status === "loaded" ? state.data : null} failed={state.status === "failed"} onRetry={reload} />;
}

function AlbumPage({ albumId, detail, failed, onRetry }: { albumId: number; detail: MediaDetail | null; failed: boolean; onRetry: () => void }) {
  const t = useTranslations("music");
  useCrumbs([{ label: t("home.title"), href: "/music" }, ...(detail ? [{ label: detail.card.title }] : [])]);
  return (
    <>
      {detail ? <AlbumHead detail={detail} /> : <MusicHeadSkeleton />}
      <div className={s.page}>
        {failed && (
          <div className={s.first}>
            <SectionFailure onRetry={onRetry} />
          </div>
        )}
        {detail && <AlbumBody detail={detail} />}
        {detail && <AlbumRelated albumId={albumId} />}
      </div>
    </>
  );
}

function AlbumHead({ detail }: { detail: MediaDetail }) {
  const t = useTranslations("music.album");
  const tw = useTranslations("work");
  const { card, episodes } = detail;
  const playQueue = usePlayerStore((st) => st.playQueue);
  const collect = useWorkCollections(card.mediaType, card.mediaId, detail.myState?.canCollect);
  const primary = detail.facets.find((f) => f.field === "artist")?.value;
  const category = detail.facets.find((f) => f.field === "category")?.value;
  const { state } = useSection(async () => (primary ? (await findArtist(primary)).artist : undefined));
  const face = state.status === "loaded" ? state.data?.coverUrl : undefined;
  const total = episodes.reduce((sum, ep) => sum + (ep.durationSeconds ?? 0), 0);
  const meta = [formatReleaseDate(detail.releaseDate, tw), episodes.length ? t("trackCount", { n: episodes.length }) : null, formatDuration(total, tw), category].filter(
    (x): x is string => !!x,
  );
  const by = (
    <>
      {face && <DeskCover url={face} aspect={1} alt="" sizes={SIZES.thumb} />}
      <b>{card.artist || primary}</b>
    </>
  );
  return (
    <MusicHead coverUrl={card.coverUrl} alt={card.title}>
      {card.albumType && <HeadKind>{t(`types.${card.albumType}`)}</HeadKind>}
      <h1>{card.title}</h1>
      {primary ? (
        <Link href={`/music/artist/${encodeURIComponent(primary)}`} className={h.by}>
          {by}
        </Link>
      ) : (
        card.artist && <div className={h.by}>{by}</div>
      )}
      <HeadMeta parts={meta} />
      {detail.description && <p className={h.desc}>{detail.description}</p>}
      {(episodes.length > 0 || collect.can) && (
        <div className={h.acts}>
          {episodes.length > 0 && (
            <Button variant="pri" className={h.btn} onClick={() => playQueue(albumTracks(detail), 0)}>
              <Play fill="currentColor" strokeWidth={0} />
              {t("playAll")}
            </Button>
          )}
          <CollectButton collect={collect} className={h.btn} />
        </div>
      )}
    </MusicHead>
  );
}

function AlbumBody({ detail }: { detail: MediaDetail }) {
  const t = useTranslations("music.album");
  const tracks = useMemo(() => albumTracks(detail), [detail]);
  if (detail.episodes.length === 0) return <p className={s.note}>{t("notPlayable")}</p>;
  return <AlbumTracks episodes={detail.episodes} tracks={tracks} fallbackTitle={detail.card.title} />;
}
