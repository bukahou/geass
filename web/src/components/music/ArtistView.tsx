"use client";

/**
 * 歌手页 (/music/artist/{名字}) —— 这位歌手 (作为主歌手) 的全部专辑。
 *
 * ⭐ 专辑走 by-facet(mediaType=album, field=artist, value=名字): 与歌手目录同一口径 (只算主歌手),
 *   目录里写"23 张", 这里翻完就是 23 张。
 * ⚠️ 没有"播放这位歌手的全部歌曲": v2 目前没有按歌手取歌曲的端点 (by-facet 不收 song),
 *   ⛔ 不在前端把他的每张专辑详情都拉一遍再拼 —— 那是聚合。需要时请后端补端点。
 * ⚠️ 名字来自网址, 是用户可控的输入 —— 只作为查询参数原样发给后端, ⛔ 不拼进任何 HTML。
 */
import { useTranslations } from "next-intl";
import { browseByFacet, listAlbumArtists } from "@/api/v2/generated/browse/browse";
import { Badge, DeskCover, useSection } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { PosterGrid } from "@/components/video/PosterGrid";
import s from "./Music.module.css";

export function ArtistView({ name }: { name: string }) {
  const t = useTranslations("music.artist");
  // 头像与专辑数取自歌手目录 (同一口径); 取不到就不显示, 不影响下面的专辑网格
  const { state } = useSection(async () => (await listAlbumArtists())?.items.find((a) => a.name === name));
  const artist = state.status === "loaded" ? state.data : undefined;
  return (
    <Wrap>
      <section className={`${s.head} ${s.artistHead}`}>
        <div>
          <DeskCover url={artist?.coverUrl ?? ""} aspect={1} alt={name} />
        </div>
        <div className={s.headTx}>
          <Badge tone="line">{t("eyebrow")}</Badge>
          <h1>{name}</h1>
          {artist && <div className={s.meta}>{t("albumCount", { n: artist.albumCount })}</div>}
        </div>
      </section>
      <PosterGrid key={name} skeletonType="album" loadPage={(cursor) => browseByFacet({ mediaType: "album", field: "artist", value: name, limit: 40, cursor })} />
    </Wrap>
  );
}
