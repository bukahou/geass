"use client";

import { useState, useEffect, useCallback } from "react";
import { RefreshCw } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { LoadingSpinner } from "@/components/ui";
import {
  MusicAlbumCard,
  MusicTrackCard,
  MusicAlbumDetailModal,
  MusicPlayerBar,
  MusicSearchBar,
} from "@/components/music";
import { useMusicPlayerContext } from "@/context/MusicPlayerContext";
import {
  randomAlbums,
  randomTracks as fetchRandomTracks, // 避开同名 state randomTracks
  searchAlbums,
  searchTracks,
  getAlbumById,
  getTrackById,
} from "@/api/album";
import { buildCoverUrl, buildAudioUrl } from "@/utils/media-url";
import type { Album, Track } from "@/types/media";
import Image from "next/image";

type SearchType = "album" | "artist" | "track";

// Map API response to frontend Album type
function mapApiAlbum(apiAlbum: any): Album {
  return {
    id: apiAlbum.albumId || apiAlbum.id,
    title: apiAlbum.title,
    artist: apiAlbum.artist,
    category: apiAlbum.category,
    coverUrl: apiAlbum.coverPath || apiAlbum.coverUrl,
    folderPath: apiAlbum.folderPath,
    releaseDate: apiAlbum.releaseDate,
    totalTracks: apiAlbum.totalTracks || 0,
    description: apiAlbum.description,
    playCount: apiAlbum.playCount || 0,
    favoriteCount: apiAlbum.favoriteCount || 0,
    createdAt: apiAlbum.createdAt,
    updatedAt: apiAlbum.updatedAt,
    tracks: apiAlbum.tracks?.map(mapApiTrack),
  };
}

// Map API response to frontend Track type
function mapApiTrack(apiTrack: any): Track {
  return {
    id: apiTrack.trackId || apiTrack.id,
    albumId: apiTrack.albumId,
    title: apiTrack.title,
    filePath: apiTrack.url || apiTrack.filePath, // 新 BFF Track.url 是完整音频 URL
    duration: apiTrack.durationSeconds || apiTrack.duration,
    trackNum: apiTrack.trackNumber || apiTrack.trackNum,
    lyrics: apiTrack.lyrics,
    playCount: apiTrack.playCount || 0,
    favoriteCount: apiTrack.favoriteCount || 0,
    createdAt: apiTrack.createdAt,
    album: apiTrack.album ? mapApiAlbum(apiTrack.album) : undefined,
  };
}

function MusicPageContent() {
  const locale = useLocale();
  const t = useTranslations("music");
  const tCommon = useTranslations("common");

  // Search state
  const [keyword, setKeyword] = useState("");
  const [searchType, setSearchType] = useState<SearchType>("album");
  const [searchResults, setSearchResults] = useState<Album[]>([]);
  const [isSearching, setIsSearching] = useState(false);

  // Album list state
  const [albumList, setAlbumList] = useState<Album[]>([]);
  const [isLoadingAlbums, setIsLoadingAlbums] = useState(false);

  // Random tracks state
  const [randomTracks, setRandomTracks] = useState<Track[]>([]);
  const [isLoadingTracks, setIsLoadingTracks] = useState(false);

  // Detail modal state
  const [selectedAlbumId, setSelectedAlbumId] = useState<number | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

  // Music player context
  const player = useMusicPlayerContext();

  // Get today's date key for caching
  const getTodayKey = () => {
    const today = new Date();
    return `daily_recommend_${today.getFullYear()}-${today.getMonth() + 1}-${today.getDate()}`;
  };

  // Load daily recommend albums (with localStorage cache)
  const loadDailyRecommend = useCallback(async (forceRefresh = false) => {
    const cacheKey = getTodayKey();

    // Try to load from cache first (unless forcing refresh)
    if (!forceRefresh) {
      try {
        const cached = localStorage.getItem(cacheKey);
        if (cached) {
          const cachedAlbums = JSON.parse(cached);
          if (Array.isArray(cachedAlbums) && cachedAlbums.length > 0) {
            setAlbumList(cachedAlbums);
            return;
          }
        }
      } catch (e) {
        // Cache read failed, continue to fetch
      }
    }

    setIsLoadingAlbums(true);
    try {
      const albums = await randomAlbums({ limit: 15 }); // 3 行 x5
      const list = albums ?? [];
      if (list.length > 0) {
        const mappedAlbums = list.map(mapApiAlbum);
        setAlbumList(mappedAlbums);
        // Save to cache
        try {
          // Clear old cache keys
          Object.keys(localStorage).forEach(key => {
            if (key.startsWith('daily_recommend_') && key !== cacheKey) {
              localStorage.removeItem(key);
            }
          });
          localStorage.setItem(cacheKey, JSON.stringify(mappedAlbums));
        } catch (e) {
          // Cache write failed, ignore
        }
      }
    } catch (error) {
      console.error("Load albums failed:", error);
    } finally {
      setIsLoadingAlbums(false);
    }
  }, []);

  // Load random tracks
  const loadRandomTracks = useCallback(async () => {
    setIsLoadingTracks(true);
    try {
      const tracks = await fetchRandomTracks({ limit: 7 }); // 新 BFF 返回裸 Track[]
      if ((tracks ?? []).length > 0) {
        // tracks/random 不带封面/歌手 — 照 iOS AlbumService: 并发 getTrackById
        // 用 TrackDetail.album 补全所属专辑 (封面 + artist), 单曲失败不影响其他
        const withAlbum = await Promise.all(
          (tracks ?? []).map(async (t) => {
            try {
              const detail = await getTrackById(t.id);
              return { ...t, album: detail.album };
            } catch {
              return t;
            }
          })
        );
        setRandomTracks(withAlbum.map(mapApiTrack));
      }
    } catch (error) {
      console.error("Load random tracks failed:", error);
    } finally {
      setIsLoadingTracks(false);
    }
  }, []);

  // 桌面客户端式锁一屏仅 lg+: 移动端是单栏自然滚动 (锁死会让堆叠内容不可达), 跟随窗口尺寸切换
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)");
    const apply = () => {
      document.body.style.overflow = mq.matches ? "hidden" : "";
    };
    apply();
    mq.addEventListener("change", apply);
    return () => {
      mq.removeEventListener("change", apply);
      document.body.style.overflow = "";
    };
  }, []);

  // Initial load
  useEffect(() => {
    loadDailyRecommend();
    loadRandomTracks();
  }, [loadDailyRecommend, loadRandomTracks]);

  // Load first random track into player (without auto-play)
  useEffect(() => {
    if (randomTracks.length > 0 && !player.currentTrack && !player.isPlaying) {
      const processedTracks = randomTracks.map((t) => ({
        ...t,
        filePath: buildAudioUrl(t.filePath),
        album: t.album
          ? {
              ...t.album,
              coverUrl: buildCoverUrl(t.album.coverUrl, "album"),
            }
          : undefined,
      }));
      player.loadPlaylist(processedTracks, 0);
    }
  }, [randomTracks, player]);

  // Handle search
  const handleSearch = useCallback(async (kw: string, type: SearchType) => {
    setKeyword(kw);
    setSearchType(type);
    if (!kw.trim()) return;

    setIsSearching(true);
    try {
      if (type === "track") {
        // 音轨搜索: 新 BFF 返回 tracks (TrackPage, 无嵌套 album)。
        // 取匹配音轨的去重 albumId, 拉各自专辑详情, 还原为专辑卡片列表。
        const page = await searchTracks({ keyword: kw, page: 1, pageSize: 20 });
        const tracks = page?.list ?? [];
        const uniqueAlbumIds = [...new Set(tracks.map((t) => t.albumId))];
        const details = await Promise.all(
          uniqueAlbumIds.map((id) => getAlbumById(id).catch(() => null))
        );
        const albums = details
          .filter((d): d is NonNullable<typeof d> => !!d?.album)
          .map((d) => mapApiAlbum({ ...d.album, tracks: d.tracks }));
        setSearchResults(albums);
      } else {
        // album(title) / artist 搜索: 返回 AlbumPage
        const by = type === "artist" ? "artist" : "title";
        const page = await searchAlbums({ keyword: kw, by, page: 1, pageSize: 20 });
        setSearchResults((page?.list ?? []).map(mapApiAlbum));
      }
    } catch (error) {
      console.error("Search failed:", error);
    } finally {
      setIsSearching(false);
    }
  }, []);

  // Back to recommend
  const backToRecommend = useCallback(() => {
    setKeyword("");
    setSearchResults([]);
  }, []);

  // Open album detail
  const handleAlbumClick = useCallback((album: Album) => {
    setSelectedAlbumId(album.id);
    setIsDetailOpen(true);
  }, []);

  // Close detail modal
  const handleCloseDetail = useCallback(() => {
    setIsDetailOpen(false);
    setSelectedAlbumId(null);
  }, []);

  // Play album tracks
  const handlePlayAlbum = useCallback(
    (tracks: Track[], startIndex: number) => {
      // Process tracks with proper URLs
      const processedTracks = tracks.map((t) => ({
        ...t,
        filePath: buildAudioUrl(t.filePath),
        album: t.album
          ? {
              ...t.album,
              coverUrl: buildCoverUrl(t.album.coverUrl, "album"),
            }
          : undefined,
      }));
      player.playFromList(processedTracks, startIndex);
      setIsDetailOpen(false);
    },
    [player]
  );

  // Play single track
  const handlePlayTrack = useCallback(
    (track: Track) => {
      const processedTrack = {
        ...track,
        filePath: buildAudioUrl(track.filePath),
        album: track.album
          ? {
              ...track.album,
              coverUrl: buildCoverUrl(track.album.coverUrl, "album"),
            }
          : undefined,
      };

      if (player.currentTrack?.id === track.id) {
        player.togglePlay();
      } else {
        player.playSingle(processedTrack);
      }
    },
    [player]
  );

  const displayAlbums = keyword ? searchResults : albumList;

  return (
    <div className="relative bg-neutral-950 text-gray-100 lg:h-[calc(100vh-4rem)] lg:overflow-hidden">
      {/* 全页氛围背景: search-music 大图 固定 + 模糊 + 压暗 (不占高度, 背景不再纯黑) */}
      <div className="fixed inset-0 pointer-events-none" aria-hidden>
        <Image
          src="/banners/search-music.webp"
          alt=""
          fill
          priority
          className="object-cover opacity-25 blur-[2px] scale-105"
          sizes="100vw"
        />
        <div className="absolute inset-0 bg-gradient-to-b from-neutral-950/70 via-neutral-950/55 to-neutral-950" />
      </div>

      {/* Main content: lg+ 锁一屏两栏内滚 (桌面客户端式); 移动 = 单栏自然滚动 (iOS AlbumListView 式) */}
      <div className="relative px-4 sm:px-6 pt-4 pb-[calc(100px+3.5rem)] lg:pb-[100px] max-w-7xl mx-auto w-full lg:h-full">
        {/* 移动单栏 (搜索/随机单曲在前) ⇄ 桌面双栏 */}
        <div className="flex flex-col lg:flex-row gap-6 lg:gap-10 lg:h-full">
          {/* Left: Albums (lg+ 内部滚动; 移动排在随机单曲之后) */}
          <div className="flex-1 min-w-0 order-2 lg:order-none lg:overflow-y-auto scrollbar-none">
            {!keyword ? (
              // Daily recommend
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                    {t("dailyRecommend")}
                  </h2>
                  <button
                    onClick={() => loadDailyRecommend(true)}
                    disabled={isLoadingAlbums}
                    className="flex items-center gap-1.5 text-sm text-violet-600 dark:text-violet-400 hover:text-violet-700 dark:hover:text-violet-300 transition disabled:opacity-50"
                  >
                    <RefreshCw
                      className={`w-4 h-4 ${
                        isLoadingAlbums ? "animate-spin" : ""
                      }`}
                    />
                    {t("refresh")}
                  </button>
                </div>

                {isLoadingAlbums ? (
                  <div className="flex justify-center py-16">
                    <LoadingSpinner size="lg" />
                  </div>
                ) : albumList.length === 0 ? (
                  <div className="text-center py-16 text-gray-400">
                    {t("noData")}
                  </div>
                ) : (
                  <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-5 gap-x-3 gap-y-4">
                    {albumList.map((album, index) => (
                      // 移动只显示前 6 张 (2列×3行, 15 张滚不完); lg+ 全量
                      <div key={album.id ?? `album-${index}`} className={index >= 6 ? "hidden lg:block" : ""}>
                        <MusicAlbumCard album={album} onClick={handleAlbumClick} />
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              // Search results
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                    {t("searchResults")}: "{keyword}"
                  </h2>
                  <button
                    onClick={backToRecommend}
                    className="text-sm text-violet-600 dark:text-violet-400 hover:text-violet-700 dark:hover:text-violet-300 transition"
                  >
                    {t("backToRecommend")}
                  </button>
                </div>

                {isSearching ? (
                  <div className="flex justify-center py-16">
                    <LoadingSpinner size="lg" />
                  </div>
                ) : searchResults.length === 0 ? (
                  <div className="text-center py-16 text-gray-400">
                    {tCommon("noData")}
                  </div>
                ) : (
                  <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-5 gap-x-3 gap-y-4">
                    {searchResults.map((album, index) => (
                      <MusicAlbumCard
                        key={album.id ?? `search-${index}`}
                        album={album}
                        onClick={handleAlbumClick}
                      />
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>

          {/* Right: Search + Random tracks (移动置顶, 随机单曲横滚架) */}
          <div className="w-full lg:w-[360px] shrink-0 order-1 lg:order-none lg:overflow-y-auto scrollbar-none">
            <div className="space-y-4 lg:sticky lg:top-6">
              {/* Search bar */}
              <MusicSearchBar onSearch={handleSearch} />

              <div className="flex items-center justify-between">
                <h2 className="text-lg font-semibold text-gray-800 dark:text-gray-200">
                  {t("randomTracks")}
                </h2>
                <button
                  onClick={loadRandomTracks}
                  disabled={isLoadingTracks}
                  className="flex items-center gap-1.5 text-sm text-violet-600 dark:text-violet-400 hover:text-violet-700 dark:hover:text-violet-300 transition disabled:opacity-50"
                >
                  <RefreshCw
                    className={`w-4 h-4 ${
                      isLoadingTracks ? "animate-spin" : ""
                    }`}
                  />
                  {t("refresh")}
                </button>
              </div>

              {isLoadingTracks ? (
                <div className="flex justify-center py-8">
                  <LoadingSpinner />
                </div>
              ) : randomTracks.length === 0 ? (
                <div className="text-center py-8 text-gray-400">
                  {t("noData")}
                </div>
              ) : (
                <>
                  {/* 移动: 3首/页横向翻页组卡 (iOS randomTrackSection 同款, snap 对齐) */}
                  <div className="lg:hidden flex gap-3 overflow-x-auto scrollbar-none snap-x snap-mandatory -mx-4 px-4">
                    {Array.from({ length: Math.ceil(randomTracks.length / 3) }, (_, p) =>
                      randomTracks.slice(p * 3, p * 3 + 3)
                    ).map((page, p) => (
                      <div
                        key={page[0]?.id ?? `page-${p}`}
                        className="shrink-0 snap-start w-[85vw] max-w-sm flex flex-col gap-2"
                      >
                        {page.map((track, index) => (
                          <MusicTrackCard
                            key={track.id ?? `track-${p}-${index}`}
                            track={track}
                            isPlaying={player.currentTrack?.id === track.id && player.isPlaying}
                            onPlay={handlePlayTrack}
                          />
                        ))}
                      </div>
                    ))}
                  </div>
                  {/* 桌面: 右栏纵列 (原样) */}
                  <div className="hidden lg:flex flex-col gap-3">
                    {randomTracks.map((track, index) => (
                      <MusicTrackCard
                        key={track.id ?? `track-${index}`}
                        track={track}
                        isPlaying={player.currentTrack?.id === track.id && player.isPlaying}
                        onPlay={handlePlayTrack}
                      />
                    ))}
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Bottom player bar */}
      <MusicPlayerBar />

      {/* Album detail modal */}
      <MusicAlbumDetailModal
        albumId={selectedAlbumId}
        isOpen={isDetailOpen}
        onClose={handleCloseDetail}
        onPlayAlbum={handlePlayAlbum}
      />
    </div>
  );
}

export default function MusicPage() {
  return <MusicPageContent />;
}
