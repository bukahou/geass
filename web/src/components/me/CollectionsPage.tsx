"use client";

/**
 * 片单 (/me/collections) —— 视频片单 / 音乐歌单两段, 每张是一行四张的大卡: 拼图 + 名字 + 件数, 自动的标「自动」。
 *
 * ⭐ 自动片单 (在追 / 收藏) 与手建片单都由后端给出, 顺序照后端 (内置的在前), 前端不区分着拼。
 * ⭐ 拼图用契约给的预览卡 (previewCards, 最多 3 张): 有几张排几张, ⛔ 不画注定空着的格子;
 *   视频优先用横版剧照 (没有就用封面), 音乐用封面。
 * ⚠️ 网页上片单只读 (新建 / 改名 / 删除 / 加入在 App 里做); 手建片单可以在详情里把作品移出。
 */
import Link from "next/link";
import type { CSSProperties } from "react";
import { useTranslations } from "next-intl";
import { listCollections } from "@/api/v2/generated/me/me";
import type { Collection } from "@/api/v2/generated/model";
import { Badge, SectionEmpty, SectionFailure, ShelfRow, SIZES, hueOf, imageAttrs, useSection, type SectionState } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useMeHero } from "./meHero";
import { jstDay } from "./format";
import s from "./Collections.module.css";

type Domain = "video" | "music";

export function CollectionsPage() {
  const t = useTranslations("me");
  const video = useSection(async () => (await listCollections({ domain: "video" }))?.items ?? []);
  const music = useSection(async () => (await listCollections({ domain: "music" }))?.items ?? []);
  const both = video.state.status === "loaded" && music.state.status === "loaded" ? [...video.state.data, ...music.state.data] : null;
  // 底图: 视频片单里第一张有预览的 (优先手建的: 内置的「在追 / 收藏」与别的页重复)
  const videos = video.state.status === "loaded" ? video.state.data : [];
  const lead = videos.find((c) => c.kind === "manual" && c.previewCards?.length) ?? videos.find((c) => c.previewCards?.length);
  useMeHero({ count: both ? t("nLists", { n: both.length }) : undefined, feature: lead?.previewCards?.[0] ?? null });
  return (
    <>
      <CollectionSection first domain="video" title={t("collectionsVideo")} state={video.state} onRetry={video.reload} />
      <CollectionSection domain="music" title={t("collectionsMusic")} state={music.state} onRetry={music.reload} />
      <p className={s.fine}>{t("collectionsReadonly")}</p>
    </>
  );
}

function CollectionSection({ title, domain, state, onRetry, first }: { title: string; domain: Domain; state: SectionState<Collection[]>; onRetry: () => void; first?: boolean }) {
  const t = useTranslations("me");
  return (
    <ShelfRow first={first} title={title} sub={state.status === "loaded" ? t("nLists", { n: state.data.length }) : undefined} noArrows>
      {state.status === "loading" && (
        <ul className={s.grid} aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <li key={i} className={s.sk} />
          ))}
        </ul>
      )}
      {state.status === "failed" && <SectionFailure onRetry={onRetry} />}
      {state.status === "loaded" &&
        (state.data.length === 0 ? (
          <SectionEmpty>{t("collectionsEmpty")}</SectionEmpty>
        ) : (
          <ul className={s.grid}>
            {state.data.map((c) => (
              <li key={c.id}>
                <CollectionCard collection={c} domain={domain} />
              </li>
            ))}
          </ul>
        ))}
    </ShelfRow>
  );
}

function CollectionCard({ collection: c, domain }: { collection: Collection; domain: Domain }) {
  const t = useTranslations("me");
  const cards = c.previewCards ?? [];
  const meta = [t("itemCount", { n: c.itemCount }), c.kind === "auto" ? t("auto") : c.updatedAt ? t("updatedOn", { date: jstDay(c.updatedAt).slice(5) }) : null].filter(Boolean).join(" · ");
  return (
    <Link href={`/me/collections/${c.id}`} className={s.card}>
      <span className={cn(s.mos, s[`n${Math.min(cards.length, 4)}`])} style={{ "--h": hueOf(c.name) } as CSSProperties}>
        {cards.slice(0, 4).map((x) => {
          const url = (domain === "video" && x.backdropUrl) || x.coverUrl;
          return url ? <img key={`${x.mediaType}-${x.mediaId}`} {...imageAttrs(url, SIZES.landscape)} alt="" loading="lazy" decoding="async" /> : <i key={`${x.mediaType}-${x.mediaId}`} />;
        })}
      </span>
      <span className={s.ct}>
        <b>{c.name}</b>
        <small>{meta}</small>
      </span>
      {c.kind === "auto" && (
        <span className={s.tag}>
          <Badge tone="ink">{t("auto")}</Badge>
        </span>
      )}
    </Link>
  );
}
