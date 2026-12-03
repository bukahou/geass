"use client";

/**
 * 全部歌曲 (/music/songs) —— 按歌去重的完整清单, 滚到底自动加载。
 *
 * ⭐ 去重是后端做的 (契约: 同一首歌收在多张专辑里也只出现一次, ⛔ 去重不放客户端)。
 * ⭐ 点哪首 / 「从头播放」, 都以【已加载的这些歌】为队列 ——
 *   ⛔ 不为了"队列完整"把剩下的页全翻完: 那是把全库拉下来, 小前端禁止。
 * ⭐ 「最新入库 / 最新发布」切换写在网址 ?sort=released:
 *   最新入库 = /browse/song; 最新发布 = /browse/song/released (按所在专辑最早的发行日)。
 * ⭐ ?artist=名字 = 只看这位歌手 (主歌手) 的歌 (歌手页「全部 N 首」进来)。
 *   只在后端已支持时生效 (见 musicData 的 grouped); 「最新发布」不能按歌手筛, 筛歌手时不给顺序切换。
 */
import { Suspense, useEffect, useRef, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { Play, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { listReleasedByType } from "@/api/v2/generated/browse/browse";
import { BlockSkeleton, Button, ScopeChip, Seg, SectionEmpty, SectionFailure, useInfiniteCards } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { usePlayerStore } from "@/store/playerStore";
import { MusicHero } from "./MusicHero";
import { SongRows } from "./SongRows";
import { songsToTracks } from "./songTrack";
import { songsPage } from "./musicData";
import s from "./Music.module.css";

export function SongList() {
  // ⚠️ 用了 useSearchParams, 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <SongListInner />
    </Suspense>
  );
}

function SongListInner() {
  const t = useTranslations("music");
  const tb = useTranslations("browse");
  useCrumbs([{ label: t("home.title"), href: "/music" }, { label: t("tabs.songs") }]);
  const params = useSearchParams();
  const rawArtist = params.get("artist") ?? "";
  const artist = rawArtist || undefined;
  const released = !artist && params.get("sort") === "released";
  const sort = artist ? (
    <ScopeChip href="/music/songs" selected keepScroll>
      {t("songs.onlyArtist", { name: artist })}
      <X aria-hidden size={14} />
    </ScopeChip>
  ) : (
    <Seg
      label={tb("sort.label")}
      value={released ? "released" : "added"}
      items={[
        { key: "added", label: tb("sort.added"), href: "/music/songs" },
        { key: "released", label: tb("sort.released"), href: "/music/songs?sort=released" },
      ]}
    />
  );
  return (
    <>
      <MusicHero tab="songs" small sub={artist ? t("songs.subArtist", { name: artist }) : t("songs.sub")} />
      <div className={s.page}>
        {/* ⭐ key 随条件变: 换顺序 / 换歌手整张清单重建, 游标与已加载的歌一并清空 */}
        <SongPages key={artist ? `a:${artist}` : released ? "released" : "added"} artist={artist} released={released} sort={sort} />
      </div>
    </>
  );
}

function SongPages({ artist, released, sort }: { artist?: string; released: boolean; sort: ReactNode }) {
  const t = useTranslations("music.songs");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const { items, status, fetchNext } = useInfiniteCards((cursor) => (released ? listReleasedByType("song", { limit: 50, cursor }) : songsPage(artist, 50, cursor)));
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "600px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);
  const tracks = songsToTracks(items);
  return (
    <>
      <div className={s.filters}>
        <Button variant="pri" size="sm" disabled={tracks.length === 0} onClick={() => playQueue(tracks, 0)}>
          <Play fill="currentColor" strokeWidth={0} />
          {t("playFromTop")}
        </Button>
        <span className={s.end}>{sort}</span>
      </div>
      {status === "loading" && items.length === 0 && <BlockSkeleton height={480} />}
      {status === "failed" && items.length === 0 && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && items.length === 0 && <SectionEmpty title={t("empty")} />}
      {items.length > 0 && <SongRows songs={items} showDate={released} />}
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "loading" && items.length > 0 && <p className={s.note}>{t("loadingMore")}</p>}
      {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}
