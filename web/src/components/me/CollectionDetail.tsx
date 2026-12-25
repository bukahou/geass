"use client";

/**
 * 片单详情 (/me/collections/{id}) —— 头部 (片单名 + 件数) + 片单里的作品网格, 滚动加载;
 * 手建的片单可以改名、删除、把作品移出 (两步确认), 自动片单都不能 (头部写明)。
 *
 * ⭐ 片单不存在 (后端 not_found) 用整屏的 404, 与「地址下没有东西」同一个样子。
 * ⭐ 开着这一页的时候片单在别处被删掉: 再动它时说一声, 回到片单页。
 * ⚠️ 别人的片单由后端按归属拒绝, 前端不判断。
 */
import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { ChevronLeft, Pencil, Trash2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { deleteCollection, getCollection, removeCollectionItem, updateCollection } from "@/api/v2/generated/me/me";
import type { Collection, MediaCard } from "@/api/v2/generated/model";
import { isNotFound } from "@/api/core/error";
import { videoDomain } from "@/components/browse/domains";
import { DeleteDialog } from "@/components/collections/DeleteDialog";
import { NameDialog } from "@/components/collections/NameDialog";
import { Button, buttonClass } from "@/components/desk";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { toast } from "@/store/toastStore";
import { PosterGrid } from "@/components/video/PosterGrid";
import { useMeHero } from "./meHero";
import { jstDay } from "./format";
import s from "./Me.module.css";

export function CollectionDetailPage({ id }: { id: number }) {
  const t = useTranslations("me");
  const tc = useTranslations("collect");
  const router = useRouter();
  // 头部 (片单名、件数) 与成员的第一页是同一个响应
  const [c, setCollection] = useState<Collection | null>(null);
  const [gone, setGone] = useState(false);
  const [first, setFirst] = useState<MediaCard | null>(null);
  const sub = c ? (c.kind === "auto" ? t("autoCollection", { name: c.name }) : c.updatedAt ? t("updatedOn", { date: jstDay(c.updatedAt).slice(5) }) : undefined) : undefined;
  useMeHero(
    gone
      ? { hidden: true }
      : { eyebrow: `${t("mine")} · ${t("links.collections")}`, title: c?.name ?? "\u00a0", count: c ? t("itemCount", { n: c.itemCount }) : undefined, sub, feature: c?.itemCount ? first : null },
  );

  // replace: 这一页的片单已经没了, 不留在后退的路上
  const backToList = (message: string) => {
    toast(message);
    router.replace("/me/collections");
  };

  if (gone) return <NotFoundView />;
  const manual = c?.kind === "manual";
  return (
    <div className={s.body}>
      <div className={s.filters}>
        <Link href="/me/collections" className={buttonClass({ size: "sm" })}>
          <ChevronLeft aria-hidden />
          {t("allCollections")}
        </Link>
        {manual && <Manage collection={c} onRenamed={(now) => setCollection((old) => old && { ...old, name: now.name, updatedAt: now.updatedAt })} onGone={backToList} />}
      </div>
      <PosterGrid
        badgeFor={() => undefined}
        emptyText={t("collectionEmpty")}
        empty={manual ? <EmptyGuide /> : undefined}
        onFirst={setFirst}
        loadPage={async (cursor) => {
          try {
            const d = await getCollection(id, { limit: 40, cursor });
            if (!cursor) setCollection(d.collection);
            return d;
          } catch (e) {
            // ⭐ 不存在是正常的结果 (整屏 404), 其余失败由网格说并给重试
            if (!cursor && isNotFound(e)) setGone(true);
            throw e;
          }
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
                          setCollection((old) => old && { ...old, itemCount: Math.max(0, old.itemCount - 1) });
                          toast(t("removedFromCollection", { title: card.title }));
                        } catch (e) {
                          if (isNotFound(e)) backToList(tc("gone"));
                          else toast(t("removeFailed"));
                        }
                      }}
                    />
                  </span>
                )
              : undefined
          }
        />
    </div>
  );
}

/** 「改名」「删除片单」 */
function Manage({ collection: c, onRenamed, onGone }: { collection: Collection; onRenamed: (now: Collection) => void; /** 片单没了 (刚删的, 或别处删的): 说一声并离开 */ onGone: (message: string) => void }) {
  const tc = useTranslations("collect");
  const [open, setOpen] = useState<"rename" | "delete" | null>(null);
  const close = () => setOpen(null);

  async function rename(name: string): Promise<string | null> {
    try {
      onRenamed(await updateCollection(c.id, { name }));
      toast(tc("renamed"));
    } catch (e) {
      if (!isNotFound(e)) return tc("renameFailed");
      onGone(tc("gone"));
    }
    close();
    return null;
  }
  async function remove(): Promise<string | null> {
    try {
      await deleteCollection(c.id);
      onGone(tc("deleted"));
    } catch (e) {
      if (!isNotFound(e)) return tc("deleteFailed");
      onGone(tc("gone"));
    }
    return null;
  }

  return (
    <div className={s.manage}>
      <Button size="sm" onClick={() => setOpen("rename")}>
        <Pencil />
        {tc("rename")}
      </Button>
      <Button size="sm" onClick={() => setOpen("delete")}>
        <Trash2 />
        {tc("delete")}
      </Button>
      {open === "rename" && <NameDialog title={tc("rename")} submitLabel={tc("save")} initial={c.name} onSubmit={rename} onClose={close} />}
      {open === "delete" && <DeleteDialog name={c.name} count={c.itemCount} onConfirm={remove} onClose={close} />}
    </div>
  );
}

/** 空的手建片单: 说清楚作品从哪里加 */
function EmptyGuide() {
  const t = useTranslations("me");
  return (
    <div className={s.guide}>
      <h2>{t("collectionEmptyTitle")}</h2>
      <p>{t("collectionEmptyHow")}</p>
      <div>
        <Button size="sm" href={videoDomain.browseHref("movie")}>
          {t("goMovies")}
        </Button>
        <Button size="sm" href={videoDomain.browseHref("anime")}>
          {t("goAnime")}
        </Button>
        <Button size="sm" href="/music">
          {t("goMusic")}
        </Button>
      </div>
    </div>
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
