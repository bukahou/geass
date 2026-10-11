"use client";

/**
 * 频道区 (B 站式) —— 领域首页顶部: 左 两枚圆形大入口 · 中 两行胶囊 (默认收起) · 右 次级入口。
 *
 * ⭐ 每个领域只放【自己的】东西 (2026-10-10 用户: 把专辑 / 歌手放在电影后面"不符合使用习惯"):
 *   视频: 动漫 / 剧集 / 电影 (带作品数) + 三类的热门标签
 *   音乐: 全部专辑 + 各歌手 (带专辑数)
 *   私密: 5 个分类 + 作品最多的演员
 * 数据: /browse/library · /browse/{type}/tags · /browse/album/artists · /browse/av/actresses
 */
import Link from "next/link";
import { useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { CalendarDays, History, ListVideo, Mic, Music2, Play, Star, Tv, UserRound, NotebookPen } from "lucide-react";
import { getLibraryOverview, listAlbumArtists, listAvActresses, listMediaTags } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { useSection, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { privateDomain, videoDomain } from "@/components/browse/domains";
import { meEntryHref } from "./routes";
import { useAuthStore } from "@/store/authStore";

type Chip = { href: string; label: string; n?: number; strong?: boolean; restricted?: boolean };

export function ChannelArea({ domain }: { domain: "video" | "music" | "private" }) {
  const t = useTranslations("channel");
  const me = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const [open, setOpen] = useState(false);
  // ⭐ 访客 (免登录浏览): 继续观看 / 今天一部 / 历史 / 收藏 … 都是个人的, 点了只会去登录 —— 不放
  const authed = useAuthStore((s) => s.isAuthenticated);
  const { state } = useSection(async (): Promise<Chip[]> => {
    const overview = await getLibraryOverview().catch(() => null);
    const count = (m: MediaType) => overview?.sections?.find((s) => s.mediaType === m)?.count;
    if (domain === "video") {
      const types = videoDomain.types.map((s) => s.mediaType);
      const tagLists = await Promise.all(types.map((m) => listMediaTags(m, { limit: 8 }).catch(() => null)));
      const chips: Chip[] = types.map((m) => ({ href: videoDomain.browseHref(m), label: typeLabel(m), n: count(m), strong: true }));
      const seen = new Set<string>();
      // ⭐ 三类的标签交错排 (每类第 1 个、每类第 2 个……), 不让某一类独占前排
      for (let i = 0; i < 8; i++)
        types.forEach((m, k) => {
          const g = tagLists[k]?.items?.[i];
          if (g?.name && !seen.has(g.name)) {
            seen.add(g.name);
            chips.push({ href: videoDomain.browseHref(m, { tag: g.id }), label: g.name });
          }
        });
      return chips;
    }
    if (domain === "music") {
      const artists = (await listAlbumArtists({ limit: 50 }).catch(() => null))?.items ?? [];
      return [
        { href: "/music/albums", label: t("allAlbums"), n: count("album"), strong: true },
        ...artists.map((a) => ({ href: `/music/artist/${encodeURIComponent(a.name)}`, label: a.name, n: a.albumCount })),
      ];
    }
    const actresses = (await listAvActresses({ limit: 18 }).catch(() => null))?.items ?? [];
    return [
      ...privateDomain.types.map((s) => ({ href: privateDomain.browseHref(s.mediaType), label: typeLabel(s.mediaType), n: count(s.mediaType), strong: true, restricted: true })),
      ...actresses.map((a) => ({ href: privateDomain.browseHref("av", { facet: { key: "actress", value: a.name } }), label: a.name, n: a.count })),
    ];
  });

  const big: { href: string; label: string; icon: ReactNode; tone: string }[] =
    domain === "video"
      ? [
          // 「继续看」是个人的, 访客不放; 「今天一部」访客也能看 (/browse/today 可选登录)
          ...(authed ? [{ href: "/me/history", label: t("continue"), icon: <Play className="size-5" fill="currentColor" />, tone: "accent" }] : []),
          { href: "/today", label: t("today"), icon: <CalendarDays className="size-5" />, tone: "green" },
        ]
      : domain === "music"
        ? [
            { href: "/music", label: t("shuffle"), icon: <Play className="size-5" fill="currentColor" />, tone: "accent" },
            { href: "/music/songs", label: t("allSongs"), icon: <Music2 className="size-5" />, tone: "green" },
          ]
        : [
            { href: privateDomain.browseHref("av"), label: t("actresses"), icon: <UserRound className="size-5" />, tone: "restricted" },
            { href: privateDomain.browseHref("voice"), label: t("voice"), icon: <Mic className="size-5" />, tone: "green" },
          ];
  // 私密区里的 历史 / 收藏 / 在追 指向「我的私密」(meEntryHref)
  const here = domain === "private" ? "/private" : "/";
  const side = [
    { href: meEntryHref("history", here), label: me("links.history"), icon: History },
    { href: meEntryHref("favorites", here), label: me("links.favorites"), icon: Star },
    { href: meEntryHref("follows", here), label: me("links.follows"), icon: Tv },
    { href: "/me/collections", label: me("links.collections"), icon: ListVideo },
    { href: "/me/diary", label: me("links.diary"), icon: NotebookPen },
  ];
  const chips = state.status === "loaded" ? state.data : [];

  return (
    <section className="channels" aria-label={t("label")}>
      {big.map((b) => (
        <Link key={b.href} href={b.href} className="big-ent">
          <span className={cn("ic", b.tone)}>{b.icon}</span>
          {b.label}
        </Link>
      ))}
      {big.length > 0 && <span className="vsep" />}
      <div className={cn("chip-grid", open && "open")}>
        {chips.map((c) => (
          <Link key={c.href} href={c.href} className={cn("chip", c.strong && "strong", c.restricted && "restricted")}>
            {c.label}
            {c.n != null && <span className="n">{c.n}</span>}
          </Link>
        ))}
      </div>
      <button type="button" className="chip more-chip" onClick={() => setOpen((v) => !v)} aria-expanded={open}>
        {open ? t("less") : t("more")}
      </button>
      {authed && (
        <>
          <span className="vsep" />
          <nav className="side-links" aria-label={t("mine")}>
            {side.map(({ href, label, icon: Icon }) => (
              <Link key={href} href={href}>
                <Icon className="size-[15px]" />
                {label}
              </Link>
            ))}
          </nav>
        </>
      )}
    </section>
  );
}
