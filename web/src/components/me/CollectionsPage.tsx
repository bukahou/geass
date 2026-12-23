"use client";

/**
 * 片单 (/me/collections) —— 视频片单与音乐歌单同一个网格, 每张是一行四张的大卡: 拼图 + 名字 + 件数, 自动的标「自动」。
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
import type { Collection, MissingPart } from "@/api/v2/generated/model";
import { Badge, MissingNote, SectionEmpty, SectionFailure, SIZES, countWithMissing, hueOf, imageAttrs, useSection, type Refilled, type SectionState } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useMeHero } from "./meHero";
import { jstDay } from "./format";
import s from "./Collections.module.css";

type Domain = "video" | "music";
type CollectionsData = { items: Collection[]; missing?: MissingPart[] };

async function loadCollections(domain: Domain): Promise<CollectionsData> {
  const r = await listCollections({ domain });
  return { items: r?.items ?? [], missing: r?.missing };
}

export function CollectionsPage() {
  const t = useTranslations("me");
  const video = useSection(() => loadCollections("video"));
  const music = useSection(() => loadCollections("music"));
  const both = video.state.status === "loaded" && music.state.status === "loaded" ? [...video.state.data.items, ...music.state.data.items] : null;
  // 底图: 视频片单里第一张有预览的 (优先手建的: 内置的「在追 / 收藏」与别的页重复)
  const videos = video.state.status === "loaded" ? video.state.data.items : [];
  const lead = videos.find((c) => c.kind === "manual" && c.previewCards?.length) ?? videos.find((c) => c.previewCards?.length);
  // ⭐ 视频片单与音乐歌单排在同一个网格里 (视频在前), 不分段; 哪一边取失败只在下面说那一边、只重试那一边
  const parts: { domain: Domain; state: SectionState<CollectionsData>; reload: () => void; refill: () => Promise<Refilled> }[] = [
    { domain: "video", ...video },
    { domain: "music", ...music },
  ];
  const missing = parts.flatMap((x) => (x.state.status === "loaded" ? (x.state.data.missing ?? []) : []));
  const total = both ? countWithMissing(both.length, missing) : undefined;
  useMeHero({ count: total !== undefined ? t("nLists", { n: total }) : undefined, feature: lead?.previewCards?.[0] ?? null });
  const items = parts.flatMap((x) => (x.state.status === "loaded" ? x.state.data.items.map((c) => ({ c, domain: x.domain })) : []));
  const loading = parts.some((x) => x.state.status === "loading");
  const failed = parts.filter((x) => x.state.status === "failed");
  return (
    <div className={s.list}>
      {parts.map((x) => (
        <MissingNote key={x.domain} parts={x.state.status === "loaded" ? x.state.data.missing : undefined} onRetry={x.refill} />
      ))}
      {items.length > 0 && (
        <ul className={s.grid}>
          {items.map(({ c, domain }) => (
            <li key={`${domain}-${c.id}`}>
              <CollectionCard collection={c} domain={domain} />
            </li>
          ))}
        </ul>
      )}
      {loading && items.length === 0 && (
        <ul className={s.grid} aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <li key={i} className={s.sk} />
          ))}
        </ul>
      )}
      {failed.map((x) => (
        <SectionFailure key={x.domain} onRetry={x.reload} />
      ))}
      {both && both.length === 0 && <SectionEmpty>{t("collectionsEmpty")}</SectionEmpty>}
      <p className={s.fine}>{t("collectionsReadonly")}</p>
    </div>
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
