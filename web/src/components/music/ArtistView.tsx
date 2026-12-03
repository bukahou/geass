"use client";

/**
 * 歌手页 (/music/artist/{名字}): 深色头部 (圆头像、「歌手 · 国家」、专辑数 / 歌曲数 / 发行年份、播放全部)
 *   → 歌曲 (两栏, 先 10 首) → 专辑 (一排) → 单曲与 EP (网格)。
 *
 * ⭐ 口径一律是【主歌手】, 与歌手目录同一口径: 目录里写「23 张」, 这里翻完就是 23 张。
 * ⭐ 数字与年份都由后端给 (歌手目录的 albumCount / songCount / firstYear / lastYear / country), 取不到的那项不画。
 * ⭐ 目录里没有这个名字 (且目录没被上限截断) ⇒ 站内统一的「找不到」。
 * ⚠️ 名字来自网址, 是用户可控的输入 —— 只作为查询参数原样发给后端, ⛔ 不拼进任何 HTML。
 */
import { displayName } from "@/components/desk/displayName";
import { useState } from "react";
import { Play } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import type { ArtistSummary } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, SectionFailure, ShelfRow, useSection, type SectionState } from "@/components/desk";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { useCrumbs } from "@/components/shell/chrome";
import { PosterGrid } from "@/components/video/PosterGrid";
import { usePlayerStore } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { AlbumShelf } from "./AlbumShelf";
import { HeadKind, MusicHead } from "./MusicHead";
import { MusicHeadSkeleton } from "./MusicHeadSkeleton";
import { SongRows } from "./SongRows";
import { songsToTracks } from "./songTrack";
import { artistAlbumsPage, findArtist, songsPage } from "./musicData";
import h from "./MusicHead.module.css";
import s from "./Music.module.css";

/** 「播放全部」一次放多少首: 一页的上限 —— ⛔ 不为了队列完整把他的歌全翻完 */
const PLAY_ALL_LIMIT = 50;

export function ArtistView({ name }: { name: string }) {
  const { state } = useSection(() => findArtist(name));
  // 目录是全的 (没被上限截断) 而里面没有这个名字 = 没有这位歌手 (手改的网址等)
  if (state.status === "loaded" && !state.data.artist && state.data.complete) return <NotFoundView />;
  return <ArtistPage name={name} state={state} />;
}

function ArtistPage({ name, state }: { name: string; state: SectionState<Awaited<ReturnType<typeof findArtist>>> }) {
  const t = useTranslations("music");
  useCrumbs([{ label: t("home.title"), href: "/music" }, { label: name }]);
  if (state.status === "loading") return <MusicHeadSkeleton round />;
  // 目录取不到: 头部只有名字, 下面照样按歌手取专辑 (不分组)
  const artist = state.status === "loaded" ? state.data.artist : undefined;
  const songs = artist?.songCount ?? 0;
  return (
    <>
      <ArtistHead name={name} artist={artist} songs={songs} />
      <div className={s.page}>
        {songs > 0 && <ArtistSongs name={name} total={songs} />}
        <GroupedAlbums name={name} first={songs === 0} />
      </div>
    </>
  );
}

function ArtistHead({ name, artist, songs }: { name: string; artist?: ArtistSummary; songs: number }) {
  const t = useTranslations("music.artist");
  const locale = useLocale();
  const playQueue = usePlayerStore((st) => st.playQueue);
  const country = artist?.country ? displayName(artist.country, "region", locale) : undefined;
  const years = artist?.firstYear && artist.lastYear ? (artist.firstYear === artist.lastYear ? `${artist.firstYear}` : `${artist.firstYear} – ${artist.lastYear}`) : undefined;
  const stats = [
    artist ? { n: String(artist.albumCount), label: t("statAlbums") } : null,
    songs ? { n: String(songs), label: t("statSongs") } : null,
    years ? { n: years, label: t("statYears") } : null,
  ].filter((x): x is { n: string; label: string } => !!x);
  async function playAll() {
    try {
      const tracks = songsToTracks((await songsPage(name, PLAY_ALL_LIMIT))?.items ?? []);
      if (tracks.length) playQueue(tracks, 0);
      else toast(t("playFailed"));
    } catch {
      toast(t("playFailed"));
    }
  }
  return (
    <MusicHead coverUrl={artist?.coverUrl ?? ""} alt={name} round>
      <HeadKind>{country ? t("eyebrowCountry", { country }) : t("eyebrow")}</HeadKind>
      <h1>{name}</h1>
      {stats.length > 0 && (
        <div className={h.stats}>
          {stats.map((x) => (
            <div key={x.label}>
              <b>{x.n}</b>
              <span>{x.label}</span>
            </div>
          ))}
        </div>
      )}
      {songs > 0 && (
        <div className={h.acts}>
          <Button variant="pri" className={h.btn} onClick={playAll}>
            <Play fill="currentColor" strokeWidth={0} />
            {t("playAll")}
          </Button>
        </div>
      )}
    </MusicHead>
  );
}

function ArtistSongs({ name, total }: { name: string; total: number }) {
  const t = useTranslations("music.artist");
  const { state, reload } = useSection(async () => (await songsPage(name, 10))?.items ?? []);
  if (state.status === "loaded" && state.data.length === 0) return null;
  return (
    <ShelfRow
      title={t("songs")}
      sub={t("songsN", { n: total })}
      more={{ label: t("allSongs", { n: total }), href: `/music/songs?artist=${encodeURIComponent(name)}` }}
      noArrows
      first
    >
      {state.status === "loading" && <BlockSkeleton height={300} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <SongRows songs={state.data} two />}
    </ShelfRow>
  );
}

/** 专辑一排 + 单曲与 EP 网格 (分组在服务端做, 各自分页) */
function GroupedAlbums({ name, first }: { name: string; first: boolean }) {
  const t = useTranslations("music.artist");
  const [singles, setSingles] = useState<number | null>(null);
  return (
    <>
      <AlbumShelf title={t("albums")} sub={(items, complete) => (complete ? t("zhangN", { n: items.length }) : undefined)} first={first} load={() => artistAlbumsPage(name, "albums", 50)} />
      {/* ⭐ 翻完一张都没有 ⇒ 整段不出现; 张数只在翻完时写 */}
      <div hidden={singles === 0}>
        <ShelfRow title={t("singles")} sub={singles ? t("zhangN", { n: singles }) : undefined} noArrows>
          <PosterGrid skeletonType="album" onTotal={setSingles} loadPage={(cursor) => artistAlbumsPage(name, "singles", 40, cursor)} />
        </ShelfRow>
      </div>
    </>
  );
}
