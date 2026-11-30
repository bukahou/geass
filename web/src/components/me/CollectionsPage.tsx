"use client";

/**
 * 片单 (/me/collections) —— 视频 / 音乐两类片单, 每张卡是四张小封面 + 名字 + 件数。
 * 片单详情 (/me/collections/{id}) —— 片单里的作品, 滚动加载; 手建的片单可以把作品移出 (两步确认)。
 *
 * ⭐ 自动片单 (在追 / 收藏) 与手建片单都由后端给出, 前端不区分着拼。自动片单不能手动移出 (写明)。
 * ⚠️ 网页上片单只读 (新建 / 改名 / 删除 / 加入在 App 里做): 那需要一套表单与确认交互, 这一版不做。
 */
import Link from "next/link";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { getCollection, listCollections, removeCollectionItem } from "@/api/v2/generated/me/me";
import type { Collection } from "@/api/v2/generated/model";
import { Badge, BlockSkeleton, Button, DeskCover, SectionEmpty, SectionFailure, coverAspect, useSection } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { toast } from "@/store/toastStore";
import { PosterGrid } from "@/components/video/PosterGrid";
import { MeSection } from "./CardListPage";
import s from "./Me.module.css";

export function CollectionsPage() {
  const t = useTranslations("me");
  const video = useSection(async () => (await listCollections({ domain: "video" }))?.items ?? []);
  const music = useSection(async () => (await listCollections({ domain: "music" }))?.items ?? []);
  return (
    <>
      <CollectionSection title={t("collectionsVideo")} state={video.state} onRetry={video.reload} />
      <CollectionSection title={t("collectionsMusic")} state={music.state} onRetry={music.reload} />
      <p className={s.fine}>{t("collectionsReadonly")}</p>
    </>
  );
}

function CollectionSection({ title, state, onRetry }: { title: string; state: ReturnType<typeof useSection<Collection[]>>["state"]; onRetry: () => void }) {
  const t = useTranslations("me");
  return (
    <MeSection title={title} count={state.status === "loaded" ? state.data.length : undefined}>
      {state.status === "loading" && <BlockSkeleton height={200} />}
      {state.status === "failed" && <SectionFailure onRetry={onRetry} />}
      {state.status === "loaded" &&
        (state.data.length === 0 ? (
          <SectionEmpty>{t("collectionsEmpty")}</SectionEmpty>
        ) : (
          <ul className={s.colls}>
            {state.data.map((c) => (
              <li key={c.id}>
                <CollectionCard collection={c} />
              </li>
            ))}
          </ul>
        ))}
    </MeSection>
  );
}

/** 片单卡上的预览格数 = 契约给的预览封面数 (previewCards 最多 3 张) —— 不画注定空着的格子 */
const PREVIEW_SLOTS = 3;

function CollectionCard({ collection }: { collection: Collection }) {
  const t = useTranslations("me");
  const covers = (collection.previewCards ?? []).slice(0, PREVIEW_SLOTS);
  return (
    <Link href={`/me/collections/${collection.id}`} className={s.coll}>
      <div className={s.pv}>
        {Array.from({ length: PREVIEW_SLOTS }, (_, i) =>
          covers[i] ? <DeskCover key={i} url={covers[i].coverUrl} aspect={coverAspect(covers[i].mediaType) > 1 ? 1 : coverAspect(covers[i].mediaType)} alt="" /> : <span key={i} className={s.pvEmpty} />,
        )}
      </div>
      <div>
        <h3>
          {collection.name}
          {collection.kind === "auto" && <Badge tone="line">{t("auto")}</Badge>}
        </h3>
        <p>{t("itemCount", { n: collection.itemCount })}</p>
      </div>
    </Link>
  );
}

export function CollectionDetailPage({ id }: { id: number }) {
  const t = useTranslations("me");
  const head = useSection(async () => (await getCollection(id, { limit: 1 }))?.collection);
  const collection = head.state.status === "loaded" ? head.state.data : undefined;
  const manual = collection?.kind === "manual";
  return (
    <>
      <PageHeader
        back={{ href: "/me/collections", label: t("links.collections") }}
        title={collection?.name ?? " "}
        count={collection?.itemCount}
        sub={collection?.kind === "auto" ? <Badge tone="line">{t("autoCollection", { name: collection.name })}</Badge> : undefined}
      />
      {head.state.status === "failed" ? (
        <SectionFailure onRetry={head.reload} />
      ) : (
        <PosterGrid
          badgeFor={() => undefined}
          loadPage={async (cursor) => {
            const d = await getCollection(id, { limit: 40, cursor });
            return { items: d?.items ?? [], nextCursor: d?.nextCursor };
          }}
          action={
            manual
              ? (card, hide) => (
                  <span className={s.rm}>
                    <RemoveButton
                      onConfirm={async () => {
                        try {
                          await removeCollectionItem(id, card.mediaType, card.mediaId);
                          hide();
                          toast(t("removedFromCollection", { title: card.title }));
                        } catch {
                          toast(t("removeFailed"));
                        }
                      }}
                    />
                  </span>
                )
              : undefined
          }
        />
      )}
    </>
  );
}

/** 移出片单: 两步确认 —— 先点「移出」, 变成「确认移出？」再点才真的移; 点别处取消 */
function RemoveButton({ onConfirm }: { onConfirm: () => void }) {
  const t = useTranslations("me");
  const [armed, setArmed] = useState(false);
  return (
    <Button size="sm" variant={armed ? "danger" : "glass"} onBlur={() => setArmed(false)} onClick={() => (armed ? (setArmed(false), onConfirm()) : setArmed(true))}>
      {armed ? t("confirmRemove") : t("remove")}
    </Button>
  );
}
