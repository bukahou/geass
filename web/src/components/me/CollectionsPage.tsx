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
import { getCollection, listCollections, removeCollectionItem } from "@/api/v2/generated/me/me";
import type { Collection } from "@/api/v2/generated/model";
import { DeskCover, SectionEmpty, SectionFailure, useSection } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { toast } from "@/store/toastStore";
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
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(100px,1fr))] gap-x-3 gap-y-5 min-[900px]:grid-cols-[repeat(auto-fill,minmax(200px,1fr))] min-[900px]:gap-x-4 min-[900px]:gap-y-6">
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

/** 扇形三张的位置: 左 / 中 (最上) / 右; 只有一张时放中间 */
const FAN: React.CSSProperties[] = [
  { left: 0, top: "8%", rotate: "-6deg", zIndex: 0 },
  { left: "19%", top: "3%", zIndex: 1 },
  { left: "38%", top: "8%", rotate: "6deg", zIndex: 2 },
];

/** 一摞三张封面 —— 片单的识别符 */
function CollectionCard({ collection }: { collection: Collection }) {
  const t = useTranslations("me");
  const covers = (collection.previewCards ?? []).slice(0, 3);
  return (
    <Link href={`/me/collections/${collection.id}`} className="group flex flex-col gap-2">
      {/* 扇形叠放 (设计稿 .stack): 左右两张各斜 6°, 中间一张压在上面 */}
      {/* ⚠️ 外框高 1.1 倍宽: 62% 宽的竖版封面高 0.93 倍宽, 再下移 8% —— 4:3 的框装不下, 会压住下面的片单名 */}
      <div className="relative aspect-[10/11]">
        {covers.length === 0 && <div className="absolute inset-x-[19%] inset-y-0 rounded-cover bg-sunken" />}
        {covers.map((c, i) => (
          <div
            key={`${c.mediaType}-${c.mediaId}`}
            className="absolute w-[62%] shadow-[0_6px_16px_rgba(0,0,0,.18)] transition-transform group-hover:-translate-y-1 motion-reduce:transition-none"
            style={FAN[covers.length === 1 ? 1 : i]}
          >
            <DeskCover url={c.coverUrl} aspect={2 / 3} alt="" />
          </div>
        ))}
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
  const collection = head.state.status === "loaded" ? head.state.data : undefined;
  // ⭐ 只有手建片单能移出 (契约: auto 片单不能增删成员); 自动片单写明原因, ⛔ 不放一个点了必 4xx 的按钮
  const manual = collection?.kind === "manual";
  return (
    <>
      <PageHeader eyebrow={t("links.collections")} title={collection?.name ?? " "} sub={collection ? t("itemCount", { n: collection.itemCount }) : undefined} />
      <div className="flex flex-col gap-4">
        <Link href="/me/collections" className="w-fit text-caption text-muted hover:text-accent-text">
          ‹ {t("links.collections")}
        </Link>
        {collection?.kind === "auto" && <p className="text-caption text-faint">{t("autoCollection", { name: collection.name })}</p>}
        {head.state.status === "failed" ? (
          <SectionFailure onRetry={head.reload} />
        ) : (
          <PosterGrid
            loadPage={async (cursor) => {
              const d = await getCollection(id, { limit: 40, cursor });
              return { items: d?.items ?? [], nextCursor: d?.nextCursor };
            }}
            action={
              manual
                ? (card, hide) => (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await removeCollectionItem(id, card.mediaType, card.mediaId);
                          hide();
                          toast(t("removedFromCollection", { title: card.title }));
                        } catch {
                          toast(t("removeFailed"));
                        }
                      }}
                      // 悬停出现; 触屏没有悬停 → 常显
                      className="absolute right-1.5 top-1.5 rounded-full bg-black/60 px-2.5 py-1 text-[12px] font-semibold text-white opacity-100 transition-opacity hover:bg-black/80 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover/item:opacity-100 focus-visible:opacity-100"
                    >
                      {t("remove")}
                    </button>
                  )
                : undefined
            }
          />
        )}
      </div>
    </>
  );
}
