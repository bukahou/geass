"use client";

/**
 * 片单 (/me/collections) —— 视频 / 音乐两类片单, 每张卡是一摞三张封面 (iOS 同款识别符)。
 * 片单详情 (/me/collections/{id}) —— 片单里的作品, 滚动加载。
 *
 * ⭐ 自动片单 (在追 / 收藏) 与手建片单都由后端给出, 前端不区分着拼。
 * ⚠️ 这一版只读: 新建 / 改名 / 删除 / 增删作品 (接口都有) 留到下一步 —— 那需要一套表单与确认交互。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { getCollection, listCollections } from "@/api/v2/generated/me/me";
import type { Collection } from "@/api/v2/generated/model";
import { DeskCover, SectionEmpty, SectionFailure, useSection } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { PosterGrid } from "@/components/video/PosterGrid";

export function CollectionsPage() {
  const t = useTranslations("me");
  const video = useSection(async () => (await listCollections({ domain: "video" }))?.items ?? []);
  const music = useSection(async () => (await listCollections({ domain: "music" }))?.items ?? []);
  return (
    <>
      <PageHeader title={t("links.collections")} />
      <div className="mx-auto flex w-full max-w-[1400px] flex-col gap-10 px-4 py-6 min-[900px]:px-8">
        <CollectionSection title={t("collectionsVideo")} state={video.state} onRetry={video.reload} />
        <CollectionSection title={t("collectionsMusic")} state={music.state} onRetry={music.reload} />
      </div>
    </>
  );
}

function CollectionSection({
  title,
  state,
  onRetry,
}: {
  title: string;
  state: ReturnType<typeof useSection<Collection[]>>["state"];
  onRetry: () => void;
}) {
  const t = useTranslations("me");
  return (
    <section className="flex flex-col gap-4">
      <h2 className="font-serif text-section font-extrabold text-ink">{title}</h2>
      {state.status === "loading" && <div className="skeleton h-40 rounded-card" aria-busy="true" />}
      {state.status === "failed" && <SectionFailure onRetry={onRetry} />}
      {state.status === "loaded" &&
        (state.data.length === 0 ? (
          <SectionEmpty>{t("collectionsEmpty")}</SectionEmpty>
        ) : (
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(180px,1fr))] gap-x-4 gap-y-6">
            {state.data.map((c) => (
              <li key={c.id}>
                <CollectionCard collection={c} />
              </li>
            ))}
          </ul>
        ))}
    </section>
  );
}

/** 一摞三张封面 —— 片单的识别符 (iOS CoverStack 同款) */
function CollectionCard({ collection }: { collection: Collection }) {
  const t = useTranslations("me");
  const covers = (collection.previewCards ?? []).slice(0, 3);
  return (
    <Link href={`/me/collections/${collection.id}`} className="group flex flex-col gap-2">
      <div className="relative aspect-square">
        {covers.length === 0 && <div className="absolute inset-0 rounded-cover bg-sunken" />}
        {covers
          .map((c, i) => (
            <div
              key={`${c.mediaType}-${c.mediaId}`}
              className="absolute w-3/5 transition-transform group-hover:-translate-y-1"
              style={{ left: `${i * 20}%`, top: `${i * 8}%`, zIndex: 3 - i }}
            >
              <DeskCover url={c.coverUrl} aspect={2 / 3} alt="" />
            </div>
          ))
          .reverse()}
      </div>
      <span className="truncate text-card-title font-semibold text-ink group-hover:text-accent-text">{collection.name}</span>
      <span className="font-mono text-numeric text-faint">{t("itemCount", { n: collection.itemCount })}</span>
    </Link>
  );
}

export function CollectionDetailPage({ id }: { id: number }) {
  const t = useTranslations("me");
  // 片单名取自第一页 (详情端点同时给片单信息与第一页作品); 网格自己再翻页
  const head = useSection(async () => (await getCollection(id, { limit: 1 }))?.collection);
  const name = head.state.status === "loaded" ? head.state.data?.name : undefined;
  return (
    <>
      <PageHeader eyebrow={t("links.collections")} title={name ?? " "} />
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 min-[900px]:px-8">
        {head.state.status === "failed" ? (
          <SectionFailure onRetry={head.reload} />
        ) : (
          <PosterGrid
            loadPage={async (cursor) => {
              const d = await getCollection(id, { limit: 40, cursor });
              return { items: d?.items ?? [], nextCursor: d?.nextCursor };
            }}
          />
        )}
      </div>
    </>
  );
}
