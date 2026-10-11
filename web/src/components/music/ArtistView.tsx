"use client";

/**
 * 歌手页 (/music/artist/{名字}) —— 这位歌手 (作为主歌手) 的全部专辑。
 *
 * ⭐ 专辑走 by-facet(mediaType=album, field=artist, value=名字): 与歌手目录同一口径 (只算主歌手),
 *   目录里写"23 张", 这里翻完就是 23 张 (dev 已实测许嵩 50 = 50)。
 * ⚠️ 没有"播放这位歌手的全部歌曲": v2 目前没有按歌手取歌曲的端点 (by-facet 不收 song),
 *   ⛔ 不在前端把他的每张专辑详情都拉一遍再拼 —— 那是聚合。需要时请后端补端点。
 * ⚠️ 名字来自网址, 是用户可控的输入 —— 只作为查询参数原样发给后端, ⛔ 不拼进任何 HTML。
 */
import { useTranslations } from "next-intl";
import { browseByFacet, listAlbumArtists } from "@/api/v2/generated/browse/browse";
import { DeskCover, useSection } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { PosterGrid } from "@/components/video/PosterGrid";

export function ArtistView({ name }: { name: string }) {
  const t = useTranslations("music.artist");
  // 专辑数取自歌手目录 (同一口径); 取不到就不显示, 不影响下面的专辑网格
  const { state } = useSection(async () => (await listAlbumArtists())?.items.find((a) => a.name === name));
  const artist = state.status === "loaded" ? state.data : undefined;
  const count = artist?.albumCount;

  return (
    <>
      <PageHeader
        eyebrow={t("eyebrow")}
        title={name}
        sub={count !== undefined ? t("albumCount", { n: count }) : undefined}
        leading={
          <div className="w-24 shrink-0 overflow-hidden rounded-full bg-sunken min-[900px]:w-30">
            {artist ? <DeskCover url={artist.coverUrl} aspect={1} alt={name} className="rounded-full" /> : <div className="aspect-square" />}
          </div>
        }
      />
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 min-[900px]:px-8">
        <PosterGrid
          skeletonType="album"
          loadPage={(cursor) => browseByFacet({ mediaType: "album", field: "artist", value: name, limit: 40, cursor })}
        />
      </div>
    </>
  );
}
