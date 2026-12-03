"use client";

/**
 * 一排歌手: 大圆头像 + 名字 + 专辑数, 可左右翻 (段头的翻页钮找 data-rail)。
 * ⭐ 顺序是后端排好的 (专辑数倒序), ⛔ 前端不重排。圆头像 (人) 与方封面 (专辑) 一眼分开。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { BlockSkeleton, DeskCover, SectionFailure, ShelfRow } from "@/components/desk";
import { useArtists } from "./useArtists";
import s from "./ArtistRail.module.css";

export function ArtistRail() {
  const t = useTranslations("music");
  const { state, reload } = useArtists();
  if (state.status === "loaded" && state.data.items.length === 0) return null;
  const total = state.status === "loaded" ? state.data.total : undefined;
  return (
    <ShelfRow title={t("home.artists")} sub={total !== undefined ? t("home.peopleN", { n: total }) : undefined}>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
        <div className={s.wrap}>
          <ul className={s.rail} data-rail aria-label={t("home.artists")} aria-busy={state.status === "loading"}>
            {state.status === "loading"
              ? Array.from({ length: 9 }, (_, i) => (
                  <li key={i} aria-hidden>
                    <BlockSkeleton height="auto" className={s.sk} />
                  </li>
                ))
              : state.data.items.map((a) => (
                  <li key={a.name}>
                    <Link href={`/music/artist/${encodeURIComponent(a.name)}`} className={s.face}>
                      <DeskCover url={a.coverUrl} aspect={1} alt={a.name} sizes={FACE_SIZES} />
                      <b>{a.name}</b>
                      <small>{t("artist.albumCount", { n: a.albumCount })}</small>
                    </Link>
                  </li>
                ))}
          </ul>
        </div>
      )}
    </ShelfRow>
  );
}

/** 头像的显示宽度: 宽屏一屏 8.6 个, 中屏 4.6 个, 窄屏 2.7 个 */
const FACE_SIZES = "(max-width: 820px) 34vw, (max-width: 1180px) 20vw, 190px";
